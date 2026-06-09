// Package http adapts the identity use cases to REST.
package http

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity/application"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity/domain"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity/domain/vo"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/apperror"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/auth"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/web"
)

// Handler serves the auth and account REST API.
type Handler struct {
	register       *application.Register
	login          *application.Login
	refresh        *application.Refresh
	logout         *application.Logout
	getProfile     *application.GetProfile
	changePassword *application.ChangePassword
	setUserRole    *application.SetUserRole
	otps           *application.OTPService
	apiKeys        *application.APIKeyService
}

// NewHandler wires the handler.
func NewHandler(
	register *application.Register,
	login *application.Login,
	refresh *application.Refresh,
	logout *application.Logout,
	getProfile *application.GetProfile,
	changePassword *application.ChangePassword,
	setUserRole *application.SetUserRole,
	otps *application.OTPService,
	apiKeys *application.APIKeyService,
) *Handler {
	return &Handler{
		register:       register,
		login:          login,
		refresh:        refresh,
		logout:         logout,
		getProfile:     getProfile,
		changePassword: changePassword,
		setUserRole:    setUserRole,
		otps:           otps,
		apiKeys:        apiKeys,
	}
}

// Routes mounts the module's endpoints.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/register", h.handleRegister)
	mux.HandleFunc("POST /api/v1/auth/login", h.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/refresh", h.handleRefresh)
	mux.HandleFunc("POST /api/v1/auth/logout", h.handleLogout)
	mux.HandleFunc("POST /api/v1/auth/password/forgot", h.handleForgotPassword)
	mux.HandleFunc("POST /api/v1/auth/password/reset", h.handleResetPassword)
	mux.HandleFunc("POST /api/v1/auth/email/request", h.handleRequestEmailVerification)
	mux.HandleFunc("POST /api/v1/auth/email/verify", h.handleVerifyEmail)
	mux.HandleFunc("GET /api/v1/me", h.handleMe)
	mux.HandleFunc("PUT /api/v1/me/password", h.handleChangePassword)
	mux.HandleFunc("POST /api/v1/api-keys", h.handleCreateAPIKey)
	mux.HandleFunc("GET /api/v1/api-keys", h.handleListAPIKeys)
	mux.HandleFunc("DELETE /api/v1/api-keys/{id}", h.handleRevokeAPIKey)
	mux.HandleFunc("POST /api/v1/api-keys/validate", h.handleValidateAPIKey)
	mux.HandleFunc("PUT /api/v1/admin/users/{id}/role", h.handleSetUserRole)
}

type userResponse struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
}

type registerRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=10,max=200"`
	FullName string `json:"full_name" validate:"required,max=200"`
}

func (h *Handler) handleRegister(w http.ResponseWriter, r *http.Request) {
	req, err := web.Decode[registerRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	user, err := h.register.Execute(r.Context(), req.Email, req.Password, req.FullName)
	if err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusCreated, map[string]any{"user": toUser(user)})
}

type loginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,max=200"`
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	req, err := web.Decode[loginRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	user, pair, err := h.login.Execute(r.Context(), req.Email, req.Password)
	if err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusOK, map[string]any{
		"access_token":            pair.Access.Token,
		"access_token_expires_at": pair.Access.ExpiresAt.Unix(),
		"refresh_token":           pair.RefreshRaw,
		"user":                    toUser(user),
	})
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

func (h *Handler) handleRefresh(w http.ResponseWriter, r *http.Request) {
	req, err := web.Decode[refreshRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	pair, err := h.refresh.Execute(r.Context(), req.RefreshToken)
	if err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusOK, map[string]any{
		"access_token":            pair.Access.Token,
		"access_token_expires_at": pair.Access.ExpiresAt.Unix(),
		"refresh_token":           pair.RefreshRaw,
	})
}

type logoutRequest struct {
	RefreshToken  string `json:"refresh_token" validate:"required"`
	AccessTokenID string `json:"access_token_id"`
}

func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request) {
	req, err := web.Decode[logoutRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	if err := h.logout.Execute(r.Context(), req.RefreshToken, req.AccessTokenID); err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusNoContent, nil)
}

type forgotPasswordRequest struct {
	Email string `json:"email" validate:"required,email"`
}

func (h *Handler) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	req, err := web.Decode[forgotPasswordRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	if err := h.otps.RequestPasswordReset(r.Context(), req.Email); err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	// Always the same response: nothing reveals whether the account exists.
	web.Respond(w, http.StatusAccepted, map[string]string{"message": "if the account exists, a code has been sent"})
}

type resetPasswordRequest struct {
	Email       string `json:"email" validate:"required,email"`
	Code        string `json:"code" validate:"required,len=6"`
	NewPassword string `json:"new_password" validate:"required,min=10,max=200"`
}

func (h *Handler) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	req, err := web.Decode[resetPasswordRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	if err := h.otps.ResetPassword(r.Context(), req.Email, req.Code, req.NewPassword); err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusNoContent, nil)
}

func (h *Handler) handleRequestEmailVerification(w http.ResponseWriter, r *http.Request) {
	userID, err := requireUser(r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	if err := h.otps.RequestEmailVerification(r.Context(), userID); err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusAccepted, map[string]string{"message": "verification code sent"})
}

type verifyEmailRequest struct {
	Code string `json:"code" validate:"required,len=6"`
}

func (h *Handler) handleVerifyEmail(w http.ResponseWriter, r *http.Request) {
	userID, err := requireUser(r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	req, err := web.Decode[verifyEmailRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	if err := h.otps.VerifyEmail(r.Context(), userID, req.Code); err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusNoContent, nil)
}

func (h *Handler) handleMe(w http.ResponseWriter, r *http.Request) {
	userID, err := requireUser(r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	user, err := h.getProfile.Execute(r.Context(), userID)
	if err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusOK, map[string]any{"user": toUser(user)})
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required"`
	NewPassword     string `json:"new_password" validate:"required,min=10,max=200"`
}

func (h *Handler) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	userID, err := requireUser(r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	req, err := web.Decode[changePasswordRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	if err := h.changePassword.Execute(r.Context(), userID, req.CurrentPassword, req.NewPassword); err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusNoContent, nil)
}

type apiKeyResponse struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Prefix    string `json:"prefix"`
	CreatedAt int64  `json:"created_at"`
	Revoked   bool   `json:"revoked"`
}

type createAPIKeyRequest struct {
	Name string `json:"name" validate:"required,max=100"`
}

func (h *Handler) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	userID, err := requireUser(r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	req, err := web.Decode[createAPIKeyRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	key, secret, err := h.apiKeys.Create(r.Context(), userID, req.Name)
	if err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	// The secret appears in this response and never again.
	web.Respond(w, http.StatusCreated, map[string]any{"api_key": toAPIKey(key), "key": secret})
}

func (h *Handler) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	userID, err := requireUser(r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	keys, err := h.apiKeys.List(r.Context(), userID)
	if err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	responses := make([]apiKeyResponse, 0, len(keys))
	for _, key := range keys {
		responses = append(responses, toAPIKey(key))
	}
	web.Respond(w, http.StatusOK, map[string]any{"api_keys": responses})
}

func (h *Handler) handleRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	userID, err := requireUser(r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	keyID, err := web.PathID(r, "id")
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	if err := h.apiKeys.Revoke(r.Context(), userID, keyID); err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusNoContent, nil)
}

type validateAPIKeyRequest struct {
	Key string `json:"key" validate:"required"`
}

func (h *Handler) handleValidateAPIKey(w http.ResponseWriter, r *http.Request) {
	req, err := web.Decode[validateAPIKeyRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	userID, role, err := h.apiKeys.Validate(r.Context(), req.Key)
	if err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusOK, map[string]any{"user_id": userID, "role": role})
}

type setUserRoleRequest struct {
	Role string `json:"role" validate:"required,max=50"`
}

// handleSetUserRole is admin-only in code: role assignment IS granting
// access, so it must not depend on editable policies.
func (h *Handler) handleSetUserRole(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.FromContext(r.Context())
	if !ok {
		web.RespondError(w, r, apperror.New(apperror.KindUnauthenticated, "unauthenticated", "authentication required"))
		return
	}
	if principal.Role != "admin" && principal.TokenType != "admin" {
		web.RespondError(w, r, apperror.New(apperror.KindPermissionDenied, "admin_required", "admin access required"))
		return
	}

	targetID, err := web.PathID(r, "id")
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	req, err := web.Decode[setUserRoleRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}

	user, err := h.setUserRole.Execute(r.Context(), targetID, req.Role)
	if err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusOK, map[string]any{"user": toUser(user)})
}

func requireUser(r *http.Request) (int64, error) {
	principal, ok := auth.FromContext(r.Context())
	if !ok {
		return 0, apperror.New(apperror.KindUnauthenticated, "unauthenticated", "authentication required")
	}
	id, err := strconv.ParseInt(principal.UserID, 10, 64)
	if err != nil || id <= 0 {
		return 0, apperror.New(apperror.KindUnauthenticated, "unauthenticated", "authentication required")
	}
	return id, nil
}

// classify maps domain sentinels onto transport-agnostic kinds in one place.
func classify(err error) error {
	switch {
	case errors.Is(err, domain.ErrEmailTaken):
		return apperror.Wrap(err, apperror.KindAlreadyExists, "email_taken", "email already registered")
	case errors.Is(err, domain.ErrInvalidCredentials), errors.Is(err, domain.ErrRefreshTokenInvalid):
		// One generic message for every credential failure: no enumeration.
		return apperror.Wrap(err, apperror.KindUnauthenticated, "invalid_credentials", "invalid credentials")
	case errors.Is(err, domain.ErrInvalidOTP):
		return apperror.Wrap(err, apperror.KindUnauthenticated, "invalid_code", "invalid or expired code")
	case errors.Is(err, domain.ErrAPIKeyNotFound):
		return apperror.Wrap(err, apperror.KindUnauthenticated, "invalid_api_key", "invalid api key")
	case errors.Is(err, domain.ErrAccountLocked):
		return apperror.Wrap(err, apperror.KindRateLimited, "account_locked", "too many attempts, try again later")
	case errors.Is(err, domain.ErrAccountDisabled):
		return apperror.Wrap(err, apperror.KindPermissionDenied, "account_disabled", "account disabled")
	case errors.Is(err, domain.ErrUserNotFound):
		return apperror.Wrap(err, apperror.KindNotFound, "user_not_found", "user not found")
	case errors.Is(err, domain.ErrConcurrentUpdate):
		return apperror.Wrap(err, apperror.KindConflict, "user_conflict", "account was modified concurrently, retry")
	case errors.Is(err, vo.ErrInvalidEmail), errors.Is(err, domain.ErrMissingName), errors.Is(err, domain.ErrInvalidRole):
		return apperror.Wrap(err, apperror.KindInvalidInput, "invalid_input", err.Error())
	default:
		return apperror.Wrap(err, apperror.KindInternal, "internal", "internal error")
	}
}

func toUser(user *domain.User) userResponse {
	return userResponse{
		ID:       user.ID(),
		Email:    user.Email().String(),
		FullName: user.FullName(),
		Role:     user.Role(),
	}
}

func toAPIKey(key *domain.APIKey) apiKeyResponse {
	return apiKeyResponse{
		ID:        key.ID(),
		Name:      key.Name(),
		Prefix:    key.Prefix(),
		CreatedAt: key.CreatedAt().Unix(),
		Revoked:   key.Revoked(),
	}
}
