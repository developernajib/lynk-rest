package application

import (
	"context"

	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain/vo"
)

// CreateNote is the create use case.
type CreateNote struct {
	notes  domain.NoteRepository
	events EventPublisher
	uow    UnitOfWork
	clock  Clock
}

// NewCreateNote wires the use case.
func NewCreateNote(notes domain.NoteRepository, events EventPublisher, uow UnitOfWork, clock Clock) *CreateNote {
	return &CreateNote{notes: notes, events: events, uow: uow, clock: clock}
}

// Execute validates input, builds the aggregate, and persists state + the
// creation event in ONE transaction. The event is published after Create so
// it carries the database-assigned id.
func (uc *CreateNote) Execute(ctx context.Context, ownerID int64, title, body string) (*domain.Note, error) {
	noteTitle, err := vo.NewTitle(title)
	if err != nil {
		return nil, err
	}

	note, err := domain.NewNote(ownerID, noteTitle, body, uc.clock.Now())
	if err != nil {
		return nil, err
	}

	err = uc.uow.WithinTransaction(ctx, func(ctx context.Context) error {
		if err := uc.notes.Create(ctx, note); err != nil {
			return err
		}
		return uc.events.Publish(ctx, []domain.Event{domain.NoteCreated{
			NoteID:     note.ID(),
			OwnerID:    note.OwnerID(),
			Title:      note.Title().String(),
			Body:       note.Body(),
			OccurredAt: note.CreatedAt(),
		}})
	})
	if err != nil {
		return nil, err
	}
	return note, nil
}
