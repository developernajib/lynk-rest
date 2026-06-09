package authz

import (
	"net/http"
	"time"

	db "github.com/developernajib/lynk-rest/services/app/internal/gen/db"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/apperror"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/auth"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/web"
)

// handler serves the ABAC REST API. Policy CRUD goes straight through sqlc
// (the engine-module pattern); the engine itself is the Checker.
type handler struct {
	pools   *mysql.Pools
	checker *Checker
}

// Routes mounts the module's endpoints.
func (h *handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/authz/check", h.check)
	mux.HandleFunc("GET /api/v1/admin/policies", h.listPolicies)
	mux.HandleFunc("PUT /api/v1/admin/policies", h.upsertPolicy)
	mux.HandleFunc("DELETE /api/v1/admin/policies/{name}", h.deletePolicy)
}

type checkRequest struct {
	ResourceType string            `json:"resource_type" validate:"required,max=100"`
	Action       string            `json:"action" validate:"required,max=100"`
	Resource     map[string]string `json:"resource"`
}

// check decides for the CALLER: the subject comes from the verified
// principal, so a client can never ask "could someone else do this".
func (h *handler) check(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.FromContext(r.Context())
	if !ok {
		web.RespondError(w, r, apperror.New(apperror.KindUnauthenticated, "unauthenticated", "authentication required"))
		return
	}
	req, err := web.Decode[checkRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}

	decision := h.checker.Decide(r.Context(), Subject{
		ID:        principal.UserID,
		Role:      principal.Role,
		TokenType: principal.TokenType,
	}, req.ResourceType, req.Action, req.Resource)

	web.Respond(w, http.StatusOK, map[string]any{"allowed": decision.Allowed, "decided_by": decision.DecidedBy})
}

type policyResponse struct {
	Name         string `json:"name"`
	Effect       string `json:"effect"`
	ResourceType string `json:"resource_type"`
	Action       string `json:"action"`
	Expression   string `json:"expression"`
	Enabled      bool   `json:"enabled"`
}

func (h *handler) listPolicies(w http.ResponseWriter, r *http.Request) {
	if err := requireAdmin(r); err != nil {
		web.RespondError(w, r, err)
		return
	}

	rows, err := db.New(h.pools.Read()).ListAllPolicies(r.Context())
	if err != nil {
		web.RespondError(w, r, apperror.Wrap(err, apperror.KindInternal, "internal", "internal error"))
		return
	}

	policies := make([]policyResponse, 0, len(rows))
	for _, row := range rows {
		policies = append(policies, policyResponse{
			Name:         row.Name,
			Effect:       row.Effect,
			ResourceType: row.ResourceType,
			Action:       row.Action,
			Expression:   row.Expression,
			Enabled:      row.Enabled,
		})
	}
	web.Respond(w, http.StatusOK, map[string]any{"policies": policies})
}

type upsertPolicyRequest struct {
	Name         string `json:"name" validate:"required,max=100"`
	Effect       string `json:"effect" validate:"required,oneof=allow deny"`
	ResourceType string `json:"resource_type" validate:"required,max=100"`
	Action       string `json:"action" validate:"required,max=100"`
	Expression   string `json:"expression" validate:"required"`
	Enabled      bool   `json:"enabled"`
}

// upsertPolicy validates (the expression must compile) and saves, then
// refreshes the local cache immediately.
func (h *handler) upsertPolicy(w http.ResponseWriter, r *http.Request) {
	if err := requireAdmin(r); err != nil {
		web.RespondError(w, r, err)
		return
	}
	req, err := web.Decode[upsertPolicyRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	if _, err := h.checker.Compile(req.Expression); err != nil {
		web.RespondError(w, r, apperror.Wrap(err, apperror.KindInvalidInput, "invalid_expression", "expression does not compile"))
		return
	}

	err = db.New(h.pools.Write).UpsertPolicy(r.Context(), db.UpsertPolicyParams{
		Name:         req.Name,
		Effect:       req.Effect,
		ResourceType: req.ResourceType,
		Action:       req.Action,
		Expression:   req.Expression,
		Enabled:      req.Enabled,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	})
	if err != nil {
		web.RespondError(w, r, apperror.Wrap(err, apperror.KindInternal, "internal", "internal error"))
		return
	}

	if err := h.checker.Refresh(r.Context()); err != nil {
		web.RespondError(w, r, apperror.Wrap(err, apperror.KindInternal, "internal", "internal error"))
		return
	}
	web.Respond(w, http.StatusOK, policyResponse(req))
}

func (h *handler) deletePolicy(w http.ResponseWriter, r *http.Request) {
	if err := requireAdmin(r); err != nil {
		web.RespondError(w, r, err)
		return
	}

	name := r.PathValue("name")
	if name == "" {
		web.RespondError(w, r, apperror.New(apperror.KindInvalidInput, "invalid_name", "policy name required"))
		return
	}

	affected, err := db.New(h.pools.Write).DeletePolicy(r.Context(), name)
	if err != nil {
		web.RespondError(w, r, apperror.Wrap(err, apperror.KindInternal, "internal", "internal error"))
		return
	}
	if affected == 0 {
		web.RespondError(w, r, apperror.New(apperror.KindNotFound, "policy_not_found", "policy not found"))
		return
	}

	if err := h.checker.Refresh(r.Context()); err != nil {
		web.RespondError(w, r, apperror.Wrap(err, apperror.KindInternal, "internal", "internal error"))
		return
	}
	web.Respond(w, http.StatusNoContent, nil)
}

// requireAdmin guards the policy CRUD in code, not policy: a broken policy
// set must never lock admins out of fixing it.
func requireAdmin(r *http.Request) error {
	principal, ok := auth.FromContext(r.Context())
	if !ok {
		return apperror.New(apperror.KindUnauthenticated, "unauthenticated", "authentication required")
	}
	if principal.Role != "admin" && principal.TokenType != "admin" {
		return apperror.New(apperror.KindPermissionDenied, "admin_required", "admin access required")
	}
	return nil
}
