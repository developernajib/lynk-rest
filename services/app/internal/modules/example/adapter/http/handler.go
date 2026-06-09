// Package http adapts the example module's use cases to REST. The handler's
// shape is uniform: resolve the principal, enforce access, call the use case
// with primitives, write JSON; web.RespondError does the error translation.
package http

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/application"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain/vo"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/apperror"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/auth"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/web"
)

// AccessChecker is the module's view of the ABAC engine, declared here with
// primitive types so modules never import each other; bootstrap adapts the
// authz checker onto it.
type AccessChecker interface {
	Allowed(ctx context.Context, subjectID, role, tokenType, resourceType, action string, resource map[string]string) bool
}

// Handler serves the notes REST API.
type Handler struct {
	createNote *application.CreateNote
	getNote    *application.GetNote
	updateNote *application.UpdateNote
	listNotes  *application.ListNotes
	access     AccessChecker
}

// NewHandler wires the handler.
func NewHandler(create *application.CreateNote, get *application.GetNote, update *application.UpdateNote, list *application.ListNotes, access AccessChecker) *Handler {
	return &Handler{createNote: create, getNote: get, updateNote: update, listNotes: list, access: access}
}

// Routes mounts the module's endpoints.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/notes", h.create)
	mux.HandleFunc("GET /api/v1/notes", h.list)
	mux.HandleFunc("GET /api/v1/notes/{id}", h.get)
	mux.HandleFunc("PUT /api/v1/notes/{id}", h.update)
}

type createNoteRequest struct {
	Title string `json:"title" validate:"required,max=200"`
	Body  string `json:"body" validate:"max=10000"`
}

type updateNoteRequest struct {
	Title string `json:"title" validate:"required,max=200"`
	Body  string `json:"body" validate:"max=10000"`
	// Version is the version the caller last read (optimistic locking).
	Version int64 `json:"version" validate:"gte=1"`
}

type noteResponse struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	ownerID, err := requireUser(r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	req, err := web.Decode[createNoteRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}

	note, err := h.createNote.Execute(r.Context(), ownerID, req.Title, req.Body)
	if err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusCreated, toResponse(note))
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	ownerID, err := requireUser(r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	id, err := web.PathID(r, "id")
	if err != nil {
		web.RespondError(w, r, err)
		return
	}

	note, err := h.getNote.Execute(r.Context(), ownerID, id)
	if err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusOK, toResponse(note))
}

// update is the module's worked ABAC example: the owner-scoped query is the
// first line of defense, the policy check the second, where runtime rules
// take effect without code changes.
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	principal, ownerID, err := requirePrincipal(r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	id, err := web.PathID(r, "id")
	if err != nil {
		web.RespondError(w, r, err)
		return
	}
	req, err := web.Decode[updateNoteRequest](r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}

	if !h.access.Allowed(r.Context(), principal.UserID, principal.Role, principal.TokenType,
		"note", "update", map[string]string{"owner_id": principal.UserID}) {
		web.RespondError(w, r, apperror.New(apperror.KindPermissionDenied, "access_denied", "not allowed to update notes"))
		return
	}

	note, err := h.updateNote.Execute(r.Context(), ownerID, id, req.Title, req.Body, req.Version)
	if err != nil {
		web.RespondError(w, r, classify(err))
		return
	}
	web.Respond(w, http.StatusOK, toResponse(note))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	ownerID, err := requireUser(r)
	if err != nil {
		web.RespondError(w, r, err)
		return
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))

	notes, err := h.listNotes.Execute(r.Context(), ownerID, int32(limit), int32(offset)) //nolint:gosec // clamped in the use case
	if err != nil {
		web.RespondError(w, r, classify(err))
		return
	}

	responses := make([]noteResponse, 0, len(notes))
	for _, note := range notes {
		responses = append(responses, toResponse(note))
	}
	web.Respond(w, http.StatusOK, map[string]any{"notes": responses})
}

// requirePrincipal returns the principal plus its numeric user id.
func requirePrincipal(r *http.Request) (auth.Principal, int64, error) {
	principal, ok := auth.FromContext(r.Context())
	if !ok {
		return auth.Principal{}, 0, apperror.New(apperror.KindUnauthenticated, "unauthenticated", "authentication required")
	}
	id, err := strconv.ParseInt(principal.UserID, 10, 64)
	if err != nil || id <= 0 {
		return auth.Principal{}, 0, apperror.New(apperror.KindUnauthenticated, "unauthenticated", "authentication required")
	}
	return principal, id, nil
}

func requireUser(r *http.Request) (int64, error) {
	_, id, err := requirePrincipal(r)
	return id, err
}

// classify maps domain sentinels onto transport-agnostic kinds in one place.
func classify(err error) error {
	switch {
	case errors.Is(err, domain.ErrNoteNotFound):
		return apperror.Wrap(err, apperror.KindNotFound, "note_not_found", "note not found")
	case errors.Is(err, domain.ErrConcurrentUpdate):
		return apperror.Wrap(err, apperror.KindConflict, "note_conflict", "note was modified concurrently, re-read and retry")
	case errors.Is(err, vo.ErrInvalidTitle), errors.Is(err, domain.ErrMissingOwner):
		return apperror.Wrap(err, apperror.KindInvalidInput, "invalid_input", err.Error())
	default:
		return apperror.Wrap(err, apperror.KindInternal, "internal", "internal error")
	}
}

func toResponse(note *domain.Note) noteResponse {
	return noteResponse{
		ID:        note.ID(),
		Title:     note.Title().String(),
		Body:      note.Body(),
		Version:   note.Version(),
		CreatedAt: note.CreatedAt(),
		UpdatedAt: note.UpdatedAt(),
	}
}
