package infrastructure

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	db "github.com/developernajib/lynk-rest/services/app/internal/gen/db"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity/domain"
	platformmysql "github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
)

// RefreshTokenRepository persists sessions. Like all auth state, reads stay
// on the primary.
type RefreshTokenRepository struct {
	pools *platformmysql.Pools
}

// NewRefreshTokenRepository builds the repository.
func NewRefreshTokenRepository(pools *platformmysql.Pools) *RefreshTokenRepository {
	return &RefreshTokenRepository{pools: pools}
}

func (r *RefreshTokenRepository) querier(ctx context.Context) *db.Queries {
	if tx, ok := platformmysql.TxFromContext(ctx); ok {
		return db.New(tx)
	}
	return db.New(r.pools.Write)
}

// Create records a freshly issued session.
func (r *RefreshTokenRepository) Create(ctx context.Context, token *domain.RefreshToken) error {
	err := r.querier(ctx).CreateRefreshToken(ctx, db.CreateRefreshTokenParams{
		UserID:    u64(token.UserID()),
		TokenHash: token.TokenHash(),
		ExpiresAt: token.ExpiresAt(),
		CreatedAt: token.CreatedAt(),
	})
	if err != nil {
		return fmt.Errorf("identity: create refresh token: %w", err)
	}
	return nil
}

// GetByHash loads by token hash.
func (r *RefreshTokenRepository) GetByHash(ctx context.Context, tokenHash string) (*domain.RefreshToken, error) {
	row, err := r.querier(ctx).GetRefreshTokenByHash(ctx, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrRefreshTokenInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("identity: get refresh token: %w", err)
	}

	var revokedAt *time.Time
	if row.RevokedAt.Valid {
		revoked := row.RevokedAt.Time
		revokedAt = &revoked
	}
	return domain.RefreshTokenFromState(
		int64(row.ID), int64(row.UserID), row.TokenHash, //nolint:gosec // ids fit int64
		row.ExpiresAt, revokedAt, row.CreatedAt,
	), nil
}

// Revoke marks one session unusable; revoking twice is a no-op.
func (r *RefreshTokenRepository) Revoke(ctx context.Context, id int64, now time.Time) error {
	err := r.querier(ctx).RevokeRefreshToken(ctx, db.RevokeRefreshTokenParams{
		RevokedAt: sql.NullTime{Time: now, Valid: true},
		ID:        u64(id),
	})
	if err != nil {
		return fmt.Errorf("identity: revoke refresh token: %w", err)
	}
	return nil
}

// RevokeAllForUser ends every live session.
func (r *RefreshTokenRepository) RevokeAllForUser(ctx context.Context, userID int64, now time.Time) error {
	err := r.querier(ctx).RevokeAllRefreshTokensForUser(ctx, db.RevokeAllRefreshTokensForUserParams{
		RevokedAt: sql.NullTime{Time: now, Valid: true},
		UserID:    u64(userID),
	})
	if err != nil {
		return fmt.Errorf("identity: revoke all refresh tokens: %w", err)
	}
	return nil
}
