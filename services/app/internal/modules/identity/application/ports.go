// Package application holds the identity module's use cases plus the ports
// its adapters implement.
package application

import (
	"context"
	"time"

	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity/domain"
)

// Clock supplies time so the use cases stay deterministic.
type Clock interface {
	Now() time.Time
}

// PasswordHasher abstracts the credential KDF (argon2id in production, with
// bcrypt verify for imported user tables).
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(stored, password string) (bool, error)
}

// AccessToken is a signed access token plus what callers need afterward.
type AccessToken struct {
	Token     string
	ID        string
	ExpiresAt time.Time
}

// TokenSigner mints access tokens; declared here so the application layer
// never imports the JWT library.
type TokenSigner interface {
	IssueAccessToken(userID int64, role string) (AccessToken, error)
}

// OpaqueTokens generates and hashes refresh tokens and API keys. The raw
// value goes to the client exactly once; only the hash is ever stored.
type OpaqueTokens interface {
	Generate() (raw, hash string, err error)
	Hash(raw string) string
}

// TokenBlacklist revokes access tokens by jti until they would expire
// anyway.
type TokenBlacklist interface {
	Revoke(ctx context.Context, jti string, ttl time.Duration) error
}

// OTPCodes generates and hashes one-time codes; only hashes are stored.
type OTPCodes interface {
	NewCode() (raw, hash string, err error)
	Hash(raw string) string
}

// Notifier delivers one-time codes out of band: email in production, a log
// line in development. Codes never travel over the event bus.
type Notifier interface {
	SendOTP(ctx context.Context, email string, purpose domain.OTPPurpose, code string) error
}

// APIKeyCache caches validated keys by hash with a bounded TTL; Drop
// supports prompt revocation.
type APIKeyCache interface {
	Lookup(ctx context.Context, keyHash string) (userID int64, role string, ok bool)
	Store(ctx context.Context, keyHash string, keyID, userID int64, role string)
	Drop(ctx context.Context, keyID int64)
}

// LoginThrottle is the account-lockout guard, keyed by the SUBMITTED
// identifier. Implementations fail OPEN: an unavailable throttle store must
// not lock every user out.
type LoginThrottle interface {
	Allowed(ctx context.Context, identifier string) bool
	RecordFailure(ctx context.Context, identifier string)
	Reset(ctx context.Context, identifier string)
}

// EventPublisher records domain events in the caller's transaction (outbox).
type EventPublisher interface {
	Publish(ctx context.Context, events []domain.Event) error
}

// UnitOfWork runs fn atomically.
type UnitOfWork interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error
}
