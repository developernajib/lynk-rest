package config

import (
	"strings"
	"time"
)

// Version is stamped at build time via the linker.
var Version = "dev"

// Config is the app's complete, typed configuration: one service carries
// both the public HTTP edge and the domain modules.
type Config struct {
	App       AppConfig
	Server    ServerConfig
	CORS      CORSConfig
	RateLimit RateLimitConfig
	Database  DatabaseConfig
	Redis     RedisConfig
	NATS      NATSConfig
	JWT       JWTConfig
	Log       LogConfig
	Telemetry TelemetryConfig
}

// AppConfig is process identity and ports.
type AppConfig struct {
	Env  string
	Name string
	// HTTPPort is the public REST API port.
	HTTPPort    int
	MetricsPort int
}

// ServerConfig hardens the public HTTP server; timeouts and body limits
// ship ON.
type ServerConfig struct {
	ReadTimeout       time.Duration
	ReadHeaderTimeout time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	MaxHeaderBytes    int
	MaxBodyBytes      int64
	HandlerTimeout    time.Duration
	// TLSCertFile/TLSKeyFile terminate public TLS here; empty behind a
	// TLS-terminating proxy.
	TLSCertFile string
	TLSKeyFile  string
}

// CORSConfig is the exact-match origin allowlist. Never "*" with credentials.
type CORSConfig struct {
	AllowedOrigins []string
}

// RateLimitConfig tunes the limiter levels.
type RateLimitConfig struct {
	GlobalPerSecond int
	PerIPPerMinute  int
}

// DatabaseConfig is the MySQL read/write split plus pool tuning.
type DatabaseConfig struct {
	// WriteDSN is the primary DSN; parseTime=true and loc=UTC are required.
	WriteDSN string
	// ReadDSNs is comma-separated in DB_READ_DSNS.
	ReadDSNs        []string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

// RedisConfig is the cache/lock/blacklist store.
type RedisConfig struct {
	URL        string
	PoolSize   int
	MaxRetries int
}

// NATSConfig is the event bus.
type NATSConfig struct {
	URL            string
	StreamReplicas int
}

// JWTConfig feeds both the token signer and the verifier.
type JWTConfig struct {
	PrivateKeyPEM   string
	PublicKeyPEM    string
	Issuer          string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
}

// LogConfig controls structured logging.
type LogConfig struct {
	Level string
	JSON  bool
}

// TelemetryConfig controls OpenTelemetry export.
type TelemetryConfig struct {
	Enabled          bool
	Endpoint         string
	TraceSampleRatio float64
}

// IsProduction keeps the "what counts as prod" rule in one place.
func (c *Config) IsProduction() bool { return c.App.Env == "production" }

// IsDevelopment reports development mode.
func (c *Config) IsDevelopment() bool { return c.App.Env == "development" }

// Load reads every setting from the environment and validates fail-fast.
func Load() (*Config, error) {
	if err := LoadDotenv(); err != nil {
		return nil, err
	}

	cfg := &Config{
		App: AppConfig{
			Env:         String("APP_ENV", "development"),
			Name:        String("APP_NAME", "app"),
			HTTPPort:    Int("HTTP_PORT", 8080),
			MetricsPort: Int("METRICS_PORT", 9090),
		},
		Server: ServerConfig{
			ReadTimeout:       Duration("HTTP_READ_TIMEOUT", 10*time.Second),
			ReadHeaderTimeout: Duration("HTTP_READ_HEADER_TIMEOUT", 5*time.Second),
			WriteTimeout:      Duration("HTTP_WRITE_TIMEOUT", 30*time.Second),
			IdleTimeout:       Duration("HTTP_IDLE_TIMEOUT", 120*time.Second),
			MaxHeaderBytes:    Int("HTTP_MAX_HEADER_BYTES", 1<<20),
			MaxBodyBytes:      int64(Int("HTTP_MAX_BODY_BYTES", 10<<20)),
			HandlerTimeout:    Duration("HTTP_HANDLER_TIMEOUT", 30*time.Second),
			TLSCertFile:       String("HTTP_TLS_CERT_FILE", ""),
			TLSKeyFile:        String("HTTP_TLS_KEY_FILE", ""),
		},
		CORS: CORSConfig{
			AllowedOrigins: splitList(String("CORS_ALLOWED_ORIGINS", "http://localhost:5173,http://localhost:3000")),
		},
		RateLimit: RateLimitConfig{
			GlobalPerSecond: Int("RATE_LIMIT_GLOBAL_PER_SECOND", 10000),
			PerIPPerMinute:  Int("RATE_LIMIT_PER_IP_PER_MINUTE", 600),
		},
		Database: DatabaseConfig{
			WriteDSN:        String("DB_WRITE_DSN", ""),
			ReadDSNs:        splitList(String("DB_READ_DSNS", "")),
			MaxOpenConns:    Int("DB_MAX_OPEN_CONNS", 0),
			MaxIdleConns:    Int("DB_MAX_IDLE_CONNS", 5),
			ConnMaxLifetime: Duration("DB_CONN_MAX_LIFETIME", 30*time.Minute),
			ConnMaxIdleTime: Duration("DB_CONN_MAX_IDLE_TIME", 5*time.Minute),
		},
		Redis: RedisConfig{
			URL:        String("REDIS_URL", ""),
			PoolSize:   Int("REDIS_POOL_SIZE", 50),
			MaxRetries: Int("REDIS_MAX_RETRIES", 3),
		},
		NATS: NATSConfig{
			URL:            String("NATS_URL", ""),
			StreamReplicas: Int("NATS_STREAM_REPLICAS", 1),
		},
		JWT: JWTConfig{
			PrivateKeyPEM:   String("JWT_PRIVATE_KEY_PEM", ""),
			PublicKeyPEM:    String("JWT_PUBLIC_KEY_PEM", ""),
			Issuer:          String("JWT_ISSUER", "lynk"),
			AccessTokenTTL:  Duration("JWT_ACCESS_TTL", 15*time.Minute),
			RefreshTokenTTL: Duration("JWT_REFRESH_TTL", 7*24*time.Hour),
		},
		Log: LogConfig{
			Level: String("LOG_LEVEL", "info"),
			JSON:  Bool("LOG_JSON", false),
		},
		Telemetry: TelemetryConfig{
			Enabled:          Bool("OTEL_ENABLED", false),
			Endpoint:         String("OTEL_ENDPOINT", "localhost:4317"),
			TraceSampleRatio: Float64("OTEL_TRACE_SAMPLE_RATIO", 1.0),
		},
	}

	v := NewValidation()
	v.Require("DB_WRITE_DSN", cfg.Database.WriteDSN)
	v.Require("REDIS_URL", cfg.Redis.URL)
	v.Require("NATS_URL", cfg.NATS.URL)
	if cfg.IsProduction() {
		v.Require("JWT_PRIVATE_KEY_PEM", cfg.JWT.PrivateKeyPEM)
		v.Require("JWT_PUBLIC_KEY_PEM", cfg.JWT.PublicKeyPEM)
	}
	v.Check(cfg.Telemetry.TraceSampleRatio >= 0 && cfg.Telemetry.TraceSampleRatio <= 1,
		"OTEL_TRACE_SAMPLE_RATIO must be between 0.0 and 1.0")
	if err := v.Err(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// splitList parses a comma-separated env value into trimmed, non-empty items.
func splitList(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	items := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			items = append(items, trimmed)
		}
	}
	return items
}
