// Package infrastructure implements the identity module's ports.
package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/go-sql-driver/mysql"

	db "github.com/developernajib/lynk-rest/services/app/internal/gen/db"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity/domain"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity/domain/vo"
	platformmysql "github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
)

// duplicateEntry is the MySQL error number for a unique-index conflict.
const duplicateEntry = 1062

// u64 narrows a validated-positive id for the generated layer's BIGINT
// UNSIGNED columns.
func u64(id int64) uint64 { return uint64(id) } //nolint:gosec // ids are positive by construction

// UserRepository persists User aggregates through sqlc.
type UserRepository struct {
	pools *platformmysql.Pools
}

// NewUserRepository builds the repository.
func NewUserRepository(pools *platformmysql.Pools) *UserRepository {
	return &UserRepository{pools: pools}
}

func (r *UserRepository) writeQuerier(ctx context.Context) *db.Queries {
	if tx, ok := platformmysql.TxFromContext(ctx); ok {
		return db.New(tx)
	}
	return db.New(r.pools.Write)
}

// Auth reads stay on the PRIMARY: replica lag on credentials is a security
// bug, not a performance trade-off.
func (r *UserRepository) authQuerier(ctx context.Context) *db.Queries {
	return r.writeQuerier(ctx)
}

// Create inserts the user and assigns the id, mapping the unique email
// index to the domain sentinel. The index, not a pre-check, is the
// duplicate guard.
func (r *UserRepository) Create(ctx context.Context, user *domain.User) error {
	id, err := r.writeQuerier(ctx).CreateUser(ctx, db.CreateUserParams{
		Email:        user.Email().String(),
		PasswordHash: user.PasswordHash(),
		FullName:     user.FullName(),
		Role:         user.Role(),
		Status:       string(user.Status()),
		Version:      user.Version(),
		CreatedAt:    user.CreatedAt(),
		UpdatedAt:    user.UpdatedAt(),
	})
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == duplicateEntry {
		return domain.ErrEmailTaken
	}
	if err != nil {
		return fmt.Errorf("identity: create user: %w", err)
	}
	user.AssignID(id)
	return nil
}

// GetByEmail loads by canonical email from the primary.
func (r *UserRepository) GetByEmail(ctx context.Context, email vo.Email) (*domain.User, error) {
	row, err := r.authQuerier(ctx).GetUserByEmail(ctx, email.String())
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("identity: get user by email: %w", err)
	}
	return userFromRow(row)
}

// GetByID loads by id from the primary.
func (r *UserRepository) GetByID(ctx context.Context, id int64) (*domain.User, error) {
	row, err := r.authQuerier(ctx).GetUserByID(ctx, u64(id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("identity: get user by id: %w", err)
	}
	return userFromRow(row)
}

// Update saves with the optimistic-lock guard.
func (r *UserRepository) Update(ctx context.Context, user *domain.User) error {
	affected, err := r.writeQuerier(ctx).UpdateUser(ctx, db.UpdateUserParams{
		PasswordHash: user.PasswordHash(),
		FullName:     user.FullName(),
		Role:         user.Role(),
		Status:       string(user.Status()),
		UpdatedAt:    user.UpdatedAt(),
		ID:           u64(user.ID()),
		Version:      user.Version(),
	})
	if err != nil {
		return fmt.Errorf("identity: update user: %w", err)
	}
	if affected == 0 {
		return domain.ErrConcurrentUpdate
	}
	return nil
}

// MarkEmailVerified stamps the verification time; idempotent.
func (r *UserRepository) MarkEmailVerified(ctx context.Context, id int64, now time.Time) error {
	err := r.writeQuerier(ctx).SetEmailVerified(ctx, db.SetEmailVerifiedParams{
		EmailVerifiedAt: sql.NullTime{Time: now, Valid: true},
		UpdatedAt:       now,
		ID:              u64(id),
	})
	if err != nil {
		return fmt.Errorf("identity: mark email verified: %w", err)
	}
	return nil
}

func userFromRow(row db.IdentityUser) (*domain.User, error) {
	email, err := vo.NewEmail(row.Email)
	if err != nil {
		return nil, fmt.Errorf("identity: corrupt user email: %w", err)
	}
	return domain.UserFromState(
		int64(row.ID), email, row.PasswordHash, row.FullName, row.Role, //nolint:gosec // ids fit int64
		domain.Status(row.Status), row.Version,
		row.CreatedAt, row.UpdatedAt,
	), nil
}
