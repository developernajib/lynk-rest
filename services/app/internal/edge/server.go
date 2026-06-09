package edge

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/developernajib/lynk-rest/services/app/internal/platform/config"
)

// EndpointLimits maps path suffixes to per-minute per-IP limits, far tighter
// than the general per-IP level on the routes attackers brute-force.
var EndpointLimits = map[string]int{
	"/auth/login":           10,
	"/auth/register":        20,
	"/auth/password/forgot": 10,
	"/auth/password/reset":  10,
	"/auth/email/request":   10,
	"/auth/email/verify":    10,
}

// BuildHandler composes the full edge chain around the REST routes. The
// order is the design: recover first, correlate, cheap header work, size and
// timeout guards, rate limits before auth (a flood must never get free
// crypto), CSRF, then auth, endpoint limits, and the routes.
//
// otelhttp wraps the whole chain: browsers send no traceparent, so the edge
// is where every distributed trace is born.
func BuildHandler(
	cfg *config.Config,
	log zerolog.Logger,
	rl *RateLimiter,
	authenticator *Authenticator,
	routes http.Handler,
) http.Handler {
	return otelhttp.NewHandler(Chain(
		routes,
		Recovery(log),
		RequestID(),
		Logger(log),
		HTTPSRedirect(cfg.IsProduction()),
		SecurityHeaders(cfg.IsProduction()),
		Gzip(),
		CORS(cfg.CORS),
		BodyLimit(cfg.Server.MaxBodyBytes),
		Timeout(cfg.Server.HandlerTimeout),
		rl.Global(cfg.RateLimit.GlobalPerSecond),
		rl.PerIP(cfg.RateLimit.PerIPPerMinute),
		CSRF(cfg.IsProduction()),
		authenticator.Middleware(),
		rl.PerEndpoint(EndpointLimits),
	), "app")
}

// Server wraps the hardened public HTTP server. Timeouts and header caps are
// non-optional: a server without them is a slowloris target.
type Server struct {
	httpServer  *http.Server
	tlsCertFile string
	tlsKeyFile  string
}

// NewServer builds the public server from config.
func NewServer(cfg *config.Config, handler http.Handler) *Server {
	return &Server{
		httpServer: &http.Server{
			Addr:              fmt.Sprintf(":%d", cfg.App.HTTPPort),
			Handler:           handler,
			ReadTimeout:       cfg.Server.ReadTimeout,
			ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
			WriteTimeout:      cfg.Server.WriteTimeout,
			IdleTimeout:       cfg.Server.IdleTimeout,
			MaxHeaderBytes:    cfg.Server.MaxHeaderBytes,
		},
		tlsCertFile: cfg.Server.TLSCertFile,
		tlsKeyFile:  cfg.Server.TLSKeyFile,
	}
}

// Start serves (TLS when certs are configured) until Stop.
func (s *Server) Start() error {
	var err error
	if s.tlsCertFile != "" && s.tlsKeyFile != "" {
		err = s.httpServer.ListenAndServeTLS(s.tlsCertFile, s.tlsKeyFile)
	} else {
		err = s.httpServer.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Stop drains in-flight requests within the context deadline.
func (s *Server) Stop(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}
