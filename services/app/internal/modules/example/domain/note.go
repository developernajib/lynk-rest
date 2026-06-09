package domain

import (
	"errors"
	"time"

	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain/vo"
)

// ErrMissingOwner guards the aggregate invariant that every note has an
// owner.
var ErrMissingOwner = errors.New("note requires an owner")

// Note is the aggregate root. The id is assigned by the database
// (AUTO_INCREMENT) when the repository inserts, so a freshly built Note has
// id 0 until Create returns.
type Note struct {
	id        int64
	ownerID   int64
	title     vo.Title
	body      string
	version   int64
	createdAt time.Time
	updatedAt time.Time

	events []Event
}

// NewNote is the validating factory. It records no creation event: the id
// does not exist until the insert, so the use case publishes NoteCreated
// after Create, inside the same transaction.
func NewNote(ownerID int64, title vo.Title, body string, now time.Time) (*Note, error) {
	if ownerID <= 0 {
		return nil, ErrMissingOwner
	}
	return &Note{
		ownerID:   ownerID,
		title:     title,
		body:      body,
		version:   1,
		createdAt: now,
		updatedAt: now,
	}, nil
}

// NoteFromState rehydrates without validation or events.
func NoteFromState(id, ownerID int64, title vo.Title, body string, version int64, createdAt, updatedAt time.Time) *Note {
	return &Note{
		id:        id,
		ownerID:   ownerID,
		title:     title,
		body:      body,
		version:   version,
		createdAt: createdAt,
		updatedAt: updatedAt,
	}
}

// AssignID stores the database-assigned id; called by the repository after
// the insert only.
func (n *Note) AssignID(id int64) { n.id = id }

// Update applies a new title and body and records the event (the id is
// known here, unlike at creation).
func (n *Note) Update(title vo.Title, body string, now time.Time) {
	n.title = title
	n.body = body
	n.updatedAt = now
	n.events = append(n.events, NoteUpdated{
		NoteID:     n.id,
		Title:      title.String(),
		Body:       body,
		Version:    n.version + 1,
		OccurredAt: now,
	})
}

// BumpVersion mirrors the database's version increment after a successful
// guarded UPDATE. Called by the repository only.
func (n *Note) BumpVersion() { n.version++ }

// PullEvents returns and clears the recorded events after a successful save.
func (n *Note) PullEvents() []Event {
	events := n.events
	n.events = nil
	return events
}

// ID returns the note id (0 before the first save).
func (n *Note) ID() int64 { return n.id }

// OwnerID returns the owning user.
func (n *Note) OwnerID() int64 { return n.ownerID }

// Title returns the current title.
func (n *Note) Title() vo.Title { return n.title }

// Body returns the current body.
func (n *Note) Body() string { return n.body }

// Version returns the optimistic-locking version.
func (n *Note) Version() int64 { return n.version }

// CreatedAt returns the creation time.
func (n *Note) CreatedAt() time.Time { return n.createdAt }

// UpdatedAt returns the last-modified time.
func (n *Note) UpdatedAt() time.Time { return n.updatedAt }
