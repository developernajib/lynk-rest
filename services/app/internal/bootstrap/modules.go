// Package bootstrap is the app's composition root: it builds the platform
// pieces, assembles modules, and owns the two process lifecycles (server and
// worker). Adding a module touches exactly this file plus the stream subject
// list.
package bootstrap

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"

	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	"github.com/developernajib/lynk-rest/services/app/internal/modules/audit"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/authz"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/example"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/identity"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/config"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/jwt"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/nats"
)

// appStream is the JetStream stream this service OWNS: only this service's
// worker declares it (EnsureStream); every consumer binds.
const appStream = "APP_EVENTS"

// appStreamSubjects must list every module's subject prefix. The worker
// converges the stream to exactly this list on boot.
var appStreamSubjects = []string{
	"example.>",
	"identity.>",
}

// Modules holds every assembled module so the server can mount routes and
// the worker can collect runners from one place.
type Modules struct {
	Example  *example.Module
	Identity *identity.Module
	Authz    *authz.Module
	Audit    *audit.Module
}

// buildModules assembles all modules.
func buildModules(
	cfg *config.Config,
	log zerolog.Logger,
	pools *mysql.Pools,
	redisClient *redis.Client,
	bus *nats.Connection,
) (*Modules, error) {
	signer, err := buildSigner(cfg, log)
	if err != nil {
		return nil, err
	}

	authzModule, err := authz.New(authz.Dependencies{Pools: pools, Log: log})
	if err != nil {
		return nil, err
	}

	return &Modules{
		Example: example.New(example.Dependencies{
			Pools:  pools,
			Bus:    bus,
			Log:    log,
			Access: abacAccess{checker: authzModule.Checker()},
		}),
		Identity: identity.New(identity.Dependencies{
			Pools:      pools,
			Bus:        bus,
			Redis:      redisClient,
			Signer:     signer,
			AccessTTL:  cfg.JWT.AccessTokenTTL,
			RefreshTTL: cfg.JWT.RefreshTokenTTL,
			Log:        log,
		}),
		Authz: authzModule,
		Audit: audit.New(audit.Dependencies{Pools: pools, Bus: bus, Log: log, Stream: appStream}),
	}, nil
}

// buildSigner parses the RS256 private key; setup resolved the material
// (configured or ephemeral) before this runs.
func buildSigner(cfg *config.Config, _ zerolog.Logger) (*jwt.Signer, error) {
	if cfg.JWT.PrivateKeyPEM == "" {
		return nil, fmt.Errorf("bootstrap: JWT private key missing after key resolution")
	}
	return jwt.NewSigner(jwt.Config{
		PrivateKeyPEM:  cfg.JWT.PrivateKeyPEM,
		Issuer:         cfg.JWT.Issuer,
		AccessTokenTTL: cfg.JWT.AccessTokenTTL,
	})
}

// resolveKeys fills cfg.JWT with a usable RS256 pair. Configured keys win;
// in development with nothing configured an EPHEMERAL pair is generated, so
// signing AND verification work out of the box (tokens die on restart).
// Production reaching this without keys is a config-validation gap, treated
// as an error.
func resolveKeys(cfg *config.Config, log zerolog.Logger) error {
	if cfg.JWT.PrivateKeyPEM != "" {
		if cfg.JWT.PublicKeyPEM == "" {
			return fmt.Errorf("bootstrap: JWT_PUBLIC_KEY_PEM must be set together with JWT_PRIVATE_KEY_PEM")
		}
		return nil
	}
	if cfg.IsProduction() {
		return fmt.Errorf("bootstrap: JWT_PRIVATE_KEY_PEM required in production")
	}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fmt.Errorf("bootstrap: generate ephemeral key: %w", err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return fmt.Errorf("bootstrap: marshal ephemeral private key: %w", err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return fmt.Errorf("bootstrap: marshal ephemeral public key: %w", err)
	}

	cfg.JWT.PrivateKeyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privDER}))
	cfg.JWT.PublicKeyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))
	log.Warn().Msg("JWT keys not set: using an EPHEMERAL dev pair (tokens die on restart)")
	return nil
}

// RoutesAll mounts every module's REST endpoints onto the mux.
func (m *Modules) RoutesAll(mux *http.ServeMux) {
	m.Example.Routes(mux)
	m.Identity.Routes(mux)
	m.Authz.Routes(mux)
	m.Audit.Routes(mux)
}

// Runners returns every background loop the worker must run: outbox relays,
// consumers, and scheduled jobs.
func (m *Modules) Runners() []runner {
	return []runner{
		m.Example.Relay(),
		m.Identity.Relay(),
		m.Audit.Runner(),
	}
}

// runner is anything that blocks in Run until its context is cancelled.
type runner interface {
	Run(ctx context.Context) error
}

// abacAccess adapts the authz checker onto the modules' primitive-typed
// AccessChecker ports, keeping modules free of cross-module imports.
type abacAccess struct {
	checker *authz.Checker
}

// Allowed evaluates one access decision.
func (a abacAccess) Allowed(ctx context.Context, subjectID, role, tokenType, resourceType, action string, resource map[string]string) bool {
	return a.checker.Decide(ctx, authz.Subject{
		ID:        subjectID,
		Role:      role,
		TokenType: tokenType,
	}, resourceType, action, resource).Allowed
}
