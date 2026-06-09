// Package identity is the working-auth module: registration, login with
// account lockout, rotating opaque refresh tokens, logout with access-token
// blacklisting, OTP flows, API keys, profile, and role administration.
package identity

import (
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	identityhttp "github.com/developernajib/lynk-rest/services/app/internal/modules/identity/adapter/http"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity/application"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity/infrastructure"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/clock"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/jwt"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/nats"
)

// Dependencies is everything the module needs from the platform.
type Dependencies struct {
	Pools      *mysql.Pools
	Bus        *nats.Connection
	Redis      *redis.Client
	Signer     *jwt.Signer
	AccessTTL  time.Duration
	RefreshTTL time.Duration
	Log        zerolog.Logger
}

// Module is the assembled identity module.
type Module struct {
	handler *identityhttp.Handler
	relay   *infrastructure.OutboxRelay
}

// New assembles the module's composition root.
func New(deps Dependencies) *Module {
	users := infrastructure.NewUserRepository(deps.Pools)
	sessions := infrastructure.NewRefreshTokenRepository(deps.Pools)
	otps := infrastructure.NewOTPRepository(deps.Pools)
	apiKeys := infrastructure.NewAPIKeyRepository(deps.Pools)
	events := infrastructure.NewOutboxPublisher(deps.Pools)
	uow := mysql.NewTxManager(deps.Pools.Write)
	systemClock := clock.System{}
	hasher := infrastructure.Argon2idHasher{}
	opaque := infrastructure.OpaqueTokens{}
	codes := infrastructure.OTPCodes{}
	signer := infrastructure.NewAccessTokenSigner(deps.Signer)
	blacklist := infrastructure.NewRedisBlacklist(deps.Redis)
	throttle := infrastructure.NewRedisLoginThrottle(deps.Redis)
	notifier := infrastructure.NewLogNotifier(deps.Log)
	keyCache := infrastructure.NewRedisAPIKeyCache(deps.Redis)

	tokens := application.NewTokenService(signer, opaque, sessions, systemClock, deps.RefreshTTL)

	handler := identityhttp.NewHandler(
		application.NewRegister(users, hasher, events, uow, systemClock),
		application.NewLogin(users, hasher, throttle, tokens),
		application.NewRefresh(users, sessions, opaque, tokens, systemClock, uow),
		application.NewLogout(sessions, opaque, blacklist, systemClock, deps.AccessTTL),
		application.NewGetProfile(users),
		application.NewChangePassword(users, sessions, hasher, events, uow, systemClock),
		application.NewSetUserRole(users, events, uow, systemClock),
		application.NewOTPService(users, otps, sessions, hasher, codes, notifier, throttle, events, uow, systemClock),
		application.NewAPIKeyService(users, apiKeys, opaque, keyCache, events, uow, systemClock),
	)

	return &Module{
		handler: handler,
		relay:   infrastructure.NewOutboxRelay(uow, deps.Bus, deps.Log),
	}
}

// Routes mounts the module's REST endpoints.
func (m *Module) Routes(mux *http.ServeMux) {
	m.handler.Routes(mux)
}

// Relay returns the outbox relay for the worker.
func (m *Module) Relay() *infrastructure.OutboxRelay {
	return m.relay
}
