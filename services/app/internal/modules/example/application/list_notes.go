package application

import (
	"context"

	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain"
)

// ListNotes is the paged-read use case.
type ListNotes struct {
	notes domain.NoteRepository
}

// NewListNotes wires the use case.
func NewListNotes(notes domain.NoteRepository) *ListNotes {
	return &ListNotes{notes: notes}
}

// Execute pages the owner's notes, newest first, clamping limits as defense
// in depth behind the handler's validation.
func (uc *ListNotes) Execute(ctx context.Context, ownerID int64, limit, offset int32) ([]*domain.Note, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return uc.notes.List(ctx, ownerID, limit, offset)
}
