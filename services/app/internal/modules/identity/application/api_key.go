package application

import (
	"context"
	"strings"

	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity/domain"
)

// apiKeyPrefix marks lynk keys so logs and scanners can recognize them.
const apiKeyPrefix = "lynk_"

// APIKeyService owns the machine-credential flows.
type APIKeyService struct {
	users  domain.UserRepository
	keys   domain.APIKeyRepository
	opaque OpaqueTokens
	cache  APIKeyCache
	events EventPublisher
	uow    UnitOfWork
	clock  Clock
}

// NewAPIKeyService wires the flows.
func NewAPIKeyService(
	users domain.UserRepository,
	keys domain.APIKeyRepository,
	opaque OpaqueTokens,
	cache APIKeyCache,
	events EventPublisher,
	uow UnitOfWork,
	clock Clock,
) *APIKeyService {
	return &APIKeyService{
		users: users, keys: keys, opaque: opaque, cache: cache,
		events: events, uow: uow, clock: clock,
	}
}

// Create mints a key and returns the full secret exactly once.
func (s *APIKeyService) Create(ctx context.Context, userID int64, name string) (*domain.APIKey, string, error) {
	raw, _, err := s.opaque.Generate()
	if err != nil {
		return nil, "", err
	}
	// The hash covers the FULL presented string, prefix included.
	full := apiKeyPrefix + raw
	hash := s.opaque.Hash(full)
	prefix := full[:len(apiKeyPrefix)+4]

	now := s.clock.Now()
	key := domain.NewAPIKey(userID, name, hash, prefix, now)

	err = s.uow.WithinTransaction(ctx, func(ctx context.Context) error {
		if err := s.keys.Create(ctx, key); err != nil {
			return err
		}
		return s.events.Publish(ctx, []domain.Event{
			domain.APIKeyCreated{UserID: userID, KeyID: key.ID(), Name: name, OccurredAt: now},
		})
	})
	if err != nil {
		return nil, "", err
	}
	return key, full, nil
}

// List returns the caller's keys, metadata only.
func (s *APIKeyService) List(ctx context.Context, userID int64) ([]*domain.APIKey, error) {
	return s.keys.ListForUser(ctx, userID)
}

// Revoke disables one of the caller's keys and drops it from the cache so
// revocation takes effect immediately.
func (s *APIKeyService) Revoke(ctx context.Context, userID, keyID int64) error {
	err := s.uow.WithinTransaction(ctx, func(ctx context.Context) error {
		if err := s.keys.Revoke(ctx, keyID, userID, s.clock.Now()); err != nil {
			return err
		}
		return s.events.Publish(ctx, []domain.Event{
			domain.APIKeyRevoked{UserID: userID, KeyID: keyID, OccurredAt: s.clock.Now()},
		})
	})
	if err != nil {
		return err
	}
	s.cache.Drop(ctx, keyID)
	return nil
}

// Validate resolves a presented key to its owner, serving repeats from the
// cache. Revoked keys, unknown keys, and disabled owners all collapse into
// ErrAPIKeyNotFound.
func (s *APIKeyService) Validate(ctx context.Context, presented string) (userID int64, role string, err error) {
	if !strings.HasPrefix(presented, apiKeyPrefix) {
		return 0, "", domain.ErrAPIKeyNotFound
	}
	hash := s.opaque.Hash(presented)

	if cachedUser, cachedRole, ok := s.cache.Lookup(ctx, hash); ok {
		return cachedUser, cachedRole, nil
	}

	key, err := s.keys.GetByHash(ctx, hash)
	if err != nil || !key.IsActive() {
		return 0, "", domain.ErrAPIKeyNotFound
	}

	owner, err := s.users.GetByID(ctx, key.UserID())
	if err != nil || !owner.CanSignIn() {
		return 0, "", domain.ErrAPIKeyNotFound
	}

	// Positive results only: a missing key must stay a database question so
	// a just-created key works immediately.
	s.cache.Store(ctx, hash, key.ID(), owner.ID(), owner.Role())
	return owner.ID(), owner.Role(), nil
}
