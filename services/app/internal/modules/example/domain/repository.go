package domain

import "context"

// NoteRepository is the persistence port, declared in the domain so the
// dependency points inward. ownerID is an explicit parameter on reads so
// ownership scoping can never be forgotten silently.
type NoteRepository interface {
	// Create inserts a new note and assigns the database id on it.
	Create(ctx context.Context, note *Note) error
	// Get loads one of the owner's notes, or ErrNoteNotFound.
	Get(ctx context.Context, ownerID, id int64) (*Note, error)
	// Update persists changes with the optimistic-lock guard, returning
	// ErrConcurrentUpdate when another writer won.
	Update(ctx context.Context, note *Note) error
	// List pages an owner's notes, newest first.
	List(ctx context.Context, ownerID int64, limit, offset int32) ([]*Note, error)
}
