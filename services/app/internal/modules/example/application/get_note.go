package application

import (
	"context"

	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain"
)

// GetNote is the single-read use case.
type GetNote struct {
	notes domain.NoteRepository
}

// NewGetNote wires the use case.
func NewGetNote(notes domain.NoteRepository) *GetNote {
	return &GetNote{notes: notes}
}

// Execute loads one note scoped to its owner.
func (uc *GetNote) Execute(ctx context.Context, ownerID, id int64) (*domain.Note, error) {
	return uc.notes.Get(ctx, ownerID, id)
}
