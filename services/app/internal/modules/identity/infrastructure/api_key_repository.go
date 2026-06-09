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

// APIKeyRepository persists machine credentials.
type APIKeyRepository struct {
	pools *platformmysql.Pools
}

// NewAPIKeyRepository builds the repository.
func NewAPIKeyRepository(pools *platformmysql.Pools) *APIKeyRepository {
	return &APIKeyRepository{pools: pools}
}

func (r *APIKeyRepository) querier(ctx context.Context) *db.Queries {
	if tx, ok := platformmysql.TxFromContext(ctx); ok {
		return db.New(tx)
	}
	return db.New(r.pools.Write)
}

// Create records a freshly minted key and assigns the id.
func (r *APIKeyRepository) Create(ctx context.Context, key *domain.APIKey) error {
	id, err := r.querier(ctx).CreateAPIKey(ctx, db.CreateAPIKeyParams{
		UserID:    u64(key.UserID()),
		Name:      key.Name(),
		KeyHash:   key.KeyHash(),
		Prefix:    key.Prefix(),
		CreatedAt: key.CreatedAt(),
	})
	if err != nil {
		return fmt.Errorf("identity: create api key: %w", err)
	}
	key.AssignID(id)
	return nil
}

// ListForUser returns the owner's keys, newest first.
func (r *APIKeyRepository) ListForUser(ctx context.Context, userID int64) ([]*domain.APIKey, error) {
	rows, err := r.querier(ctx).ListAPIKeysForUser(ctx, u64(userID))
	if err != nil {
		return nil, fmt.Errorf("identity: list api keys: %w", err)
	}

	keys := make([]*domain.APIKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, apiKeyFromRow(row))
	}
	return keys, nil
}

// GetByHash loads by key hash.
func (r *APIKeyRepository) GetByHash(ctx context.Context, keyHash string) (*domain.APIKey, error) {
	row, err := r.querier(ctx).GetAPIKeyByHash(ctx, keyHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrAPIKeyNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("identity: get api key: %w", err)
	}
	return apiKeyFromRow(row), nil
}

// Revoke disables one of the owner's keys; zero rows means not theirs or
// already revoked.
func (r *APIKeyRepository) Revoke(ctx context.Context, id, userID int64, now time.Time) error {
	affected, err := r.querier(ctx).RevokeAPIKey(ctx, db.RevokeAPIKeyParams{
		RevokedAt: sql.NullTime{Time: now, Valid: true},
		ID:        u64(id),
		UserID:    u64(userID),
	})
	if err != nil {
		return fmt.Errorf("identity: revoke api key: %w", err)
	}
	if affected == 0 {
		return domain.ErrAPIKeyNotFound
	}
	return nil
}

func apiKeyFromRow(row db.IdentityApiKey) *domain.APIKey {
	var revokedAt *time.Time
	if row.RevokedAt.Valid {
		revoked := row.RevokedAt.Time
		revokedAt = &revoked
	}
	return domain.APIKeyFromState(
		int64(row.ID), int64(row.UserID), row.Name, //nolint:gosec // ids fit int64
		row.KeyHash, row.Prefix, row.CreatedAt, revokedAt,
	)
}
