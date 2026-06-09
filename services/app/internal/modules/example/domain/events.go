package domain

import "time"

// Event is a fact the module records for the outside world, published
// through the transactional outbox. Events are FAT (they carry what
// consumers need) and never carry secrets.
type Event interface {
	// Subject is the bus routing key, e.g. "example.note.created".
	Subject() string
}

// NoteCreated is published by the create use case after the insert assigns
// the id.
type NoteCreated struct {
	NoteID     int64
	OwnerID    int64
	Title      string
	Body       string
	OccurredAt time.Time
}

// Subject implements Event.
func (NoteCreated) Subject() string { return "example.note.created" }

// NoteUpdated is raised on every successful update.
type NoteUpdated struct {
	NoteID     int64
	Title      string
	Body       string
	Version    int64
	OccurredAt time.Time
}

// Subject implements Event.
func (NoteUpdated) Subject() string { return "example.note.updated" }
