// Package infrastructure implements the example module's ports: sqlc-backed
// persistence and the transactional outbox.
package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	db "github.com/developernajib/lynk-rest/services/app/internal/gen/db"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain/vo"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
)

// u64 narrows a validated-positive id for the generated layer's BIGINT
// UNSIGNED columns.
func u64(id int64) uint64 { return uint64(id) } //nolint:gosec // ids are positive by construction

// NoteRepository persists Note aggregates through sqlc-generated queries.
type NoteRepository struct {
	pools *mysql.Pools
}

// NewNoteRepository builds the repository on the shared pools.
func NewNoteRepository(pools *mysql.Pools) *NoteRepository {
	return &NoteRepository{pools: pools}
}

// writeQuerier joins the active transaction when one is in the context,
// otherwise it uses the primary pool.
func (r *NoteRepository) writeQuerier(ctx context.Context) *db.Queries {
	if tx, ok := mysql.TxFromContext(ctx); ok {
		return db.New(tx)
	}
	return db.New(r.pools.Write)
}

// readQuerier serves staleness-tolerant reads from a replica; reads inside a
// transaction join it for read-your-writes.
func (r *NoteRepository) readQuerier(ctx context.Context) *db.Queries {
	if tx, ok := mysql.TxFromContext(ctx); ok {
		return db.New(tx)
	}
	return db.New(r.pools.Read())
}

// Create inserts the aggregate and assigns the AUTO_INCREMENT id on it.
func (r *NoteRepository) Create(ctx context.Context, note *domain.Note) error {
	id, err := r.writeQuerier(ctx).CreateNote(ctx, db.CreateNoteParams{
		OwnerID:   u64(note.OwnerID()),
		Title:     note.Title().String(),
		Body:      note.Body(),
		Version:   note.Version(),
		CreatedAt: note.CreatedAt(),
		UpdatedAt: note.UpdatedAt(),
	})
	if err != nil {
		return fmt.Errorf("example: create note: %w", err)
	}
	note.AssignID(id)
	return nil
}

// Get loads one of the owner's notes.
func (r *NoteRepository) Get(ctx context.Context, ownerID, id int64) (*domain.Note, error) {
	row, err := r.readQuerier(ctx).GetNote(ctx, db.GetNoteParams{ID: u64(id), OwnerID: u64(ownerID)})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNoteNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("example: get note: %w", err)
	}
	return noteFromRow(row)
}

// Update saves with the optimistic-lock guard; zero affected rows means a
// concurrent writer won.
func (r *NoteRepository) Update(ctx context.Context, note *domain.Note) error {
	affected, err := r.writeQuerier(ctx).UpdateNote(ctx, db.UpdateNoteParams{
		Title:     note.Title().String(),
		Body:      note.Body(),
		UpdatedAt: note.UpdatedAt(),
		ID:        u64(note.ID()),
		OwnerID:   u64(note.OwnerID()),
		Version:   note.Version(),
	})
	if err != nil {
		return fmt.Errorf("example: update note: %w", err)
	}
	if affected == 0 {
		return domain.ErrConcurrentUpdate
	}
	// Mirror the database's version bump so the caller returns the version
	// the next update must present.
	note.BumpVersion()
	return nil
}

// List pages an owner's notes, newest first, from a replica.
func (r *NoteRepository) List(ctx context.Context, ownerID int64, limit, offset int32) ([]*domain.Note, error) {
	rows, err := r.readQuerier(ctx).ListNotes(ctx, db.ListNotesParams{
		OwnerID: u64(ownerID),
		Limit:   limit,
		Offset:  offset,
	})
	if err != nil {
		return nil, fmt.Errorf("example: list notes: %w", err)
	}

	notes := make([]*domain.Note, 0, len(rows))
	for _, row := range rows {
		note, err := noteFromRow(row)
		if err != nil {
			return nil, err
		}
		notes = append(notes, note)
	}
	return notes, nil
}

func noteFromRow(row db.ExampleNote) (*domain.Note, error) {
	title, err := vo.NewTitle(row.Title)
	if err != nil {
		return nil, fmt.Errorf("example: corrupt note title: %w", err)
	}
	return domain.NoteFromState(
		int64(row.ID), int64(row.OwnerID), title, row.Body, //nolint:gosec // ids fit int64
		row.Version, row.CreatedAt, row.UpdatedAt,
	), nil
}
