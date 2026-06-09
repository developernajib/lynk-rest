package audit

import (
	"net/http"
	"strconv"
	"time"

	db "github.com/developernajib/lynk-rest/services/app/internal/gen/db"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/apperror"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/auth"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/web"
)

// handler serves the audit REST API.
type handler struct {
	pools *mysql.Pools
}

// Routes mounts the module's endpoints.
func (h *handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/audit-log", h.list)
}

type entryResponse struct {
	ID         int64     `json:"id"`
	Subject    string    `json:"subject"`
	Payload    string    `json:"payload"`
	OccurredAt time.Time `json:"occurred_at"`
	RecordedAt time.Time `json:"recorded_at"`
}

// list pages the ledger, newest first. Admin-only: the ledger spans every
// module and every user.
func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.FromContext(r.Context())
	if !ok {
		web.RespondError(w, r, apperror.New(apperror.KindUnauthenticated, "unauthenticated", "authentication required"))
		return
	}
	if principal.Role != "admin" && principal.TokenType != "admin" {
		web.RespondError(w, r, apperror.New(apperror.KindPermissionDenied, "admin_required", "admin access required"))
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}

	rows, err := db.New(h.pools.Read()).ListAuditEntries(r.Context(), db.ListAuditEntriesParams{
		SubjectPrefix: r.URL.Query().Get("subject_prefix"),
		Limit:         int32(limit),  //nolint:gosec // clamped above
		Offset:        int32(offset), //nolint:gosec // clamped above
	})
	if err != nil {
		web.RespondError(w, r, apperror.Wrap(err, apperror.KindInternal, "internal", "internal error"))
		return
	}

	entries := make([]entryResponse, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, entryResponse{
			ID:         int64(row.ID), //nolint:gosec // ids fit int64
			Subject:    row.Subject,
			Payload:    string(row.Payload),
			OccurredAt: row.OccurredAt,
			RecordedAt: row.RecordedAt,
		})
	}
	web.Respond(w, http.StatusOK, map[string]any{"entries": entries})
}
