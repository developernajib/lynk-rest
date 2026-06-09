package application

import (
	"context"

	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain/vo"
)

// UpdateNote is the update use case with optimistic-lock handling.
type UpdateNote struct {
	notes  domain.NoteRepository
	events EventPublisher
	uow    UnitOfWork
	clock  Clock
}

// NewUpdateNote wires the use case.
func NewUpdateNote(notes domain.NoteRepository, events EventPublisher, uow UnitOfWork, clock Clock) *UpdateNote {
	return &UpdateNote{notes: notes, events: events, uow: uow, clock: clock}
}

// Execute re-reads the aggregate, applies the change, and saves guarded by
// the version the CALLER last saw: a stale client gets a conflict, never a
// silent overwrite.
func (uc *UpdateNote) Execute(ctx context.Context, ownerID, id int64, title, body string, version int64) (*domain.Note, error) {
	noteTitle, err := vo.NewTitle(title)
	if err != nil {
		return nil, err
	}

	var updated *domain.Note
	err = uc.uow.WithinTransaction(ctx, func(ctx context.Context) error {
		note, err := uc.notes.Get(ctx, ownerID, id)
		if err != nil {
			return err
		}
		if note.Version() != version {
			return domain.ErrConcurrentUpdate
		}

		note.Update(noteTitle, body, uc.clock.Now())
		if err := uc.notes.Update(ctx, note); err != nil {
			return err
		}
		if err := uc.events.Publish(ctx, note.PullEvents()); err != nil {
			return err
		}
		updated = note
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}
