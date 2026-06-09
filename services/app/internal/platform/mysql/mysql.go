// Package mysql provides the database connection pools and the transaction
// manager. It hands repositories ready pools; repositories own the SQL.
//
// The pools implement the read/write split: writes and read-your-writes/
// auth reads use Write (the primary), staleness-tolerant reads use Read(),
// which balances across any number of replicas.
package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/XSAM/otelsql"
	_ "github.com/go-sql-driver/mysql" // database/sql driver registration
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// Config holds the pool settings. Zero values take the documented defaults.
type Config struct {
	// WriteDSN is the primary (read-write) DSN, e.g.
	// "user:pass@tcp(host:3306)/db?parseTime=true&loc=UTC". Required.
	WriteDSN string
	// ReadDSNs lists zero or more read-replica DSNs, balanced round-robin.
	// Empty means reads run on the primary.
	ReadDSNs []string
	// MaxOpenConns caps connections per pool. Default 4 per CPU.
	MaxOpenConns int
	// MaxIdleConns keeps warm connections. Default 5.
	MaxIdleConns int
	// ConnMaxLifetime recycles connections. Default 30m.
	ConnMaxLifetime time.Duration
	// ConnMaxIdleTime releases idle connections. Default 5m.
	ConnMaxIdleTime time.Duration
}

func (c Config) withDefaults() Config {
	if c.MaxOpenConns <= 0 {
		c.MaxOpenConns = 4 * runtime.GOMAXPROCS(0)
	}
	if c.MaxIdleConns <= 0 {
		c.MaxIdleConns = 5
	}
	if c.ConnMaxLifetime <= 0 {
		c.ConnMaxLifetime = 30 * time.Minute
	}
	if c.ConnMaxIdleTime <= 0 {
		c.ConnMaxIdleTime = 5 * time.Minute
	}
	return c
}

// Pools bundles the primary pool with the replica pools. Writes and
// read-your-writes use Write; staleness-tolerant reads use Read().
type Pools struct {
	// Write is the primary, read-write pool.
	Write *sql.DB

	reads []*sql.DB
	next  atomic.Uint64
}

// Connect builds the primary and every configured replica pool, verifying
// connectivity on each.
func Connect(ctx context.Context, cfg Config) (*Pools, error) {
	cfg = cfg.withDefaults()

	write, err := newPool(ctx, cfg.WriteDSN, cfg)
	if err != nil {
		return nil, fmt.Errorf("mysql: connect primary: %w", err)
	}

	reads := make([]*sql.DB, 0, len(cfg.ReadDSNs))
	for i, dsn := range cfg.ReadDSNs {
		read, err := newPool(ctx, dsn, cfg)
		if err != nil {
			_ = write.Close()
			for _, opened := range reads {
				_ = opened.Close()
			}
			return nil, fmt.Errorf("mysql: connect replica %d: %w", i+1, err)
		}
		reads = append(reads, read)
	}

	return &Pools{Write: write, reads: reads}, nil
}

// Read returns the pool for staleness-tolerant reads: the primary when no
// replica is configured, otherwise the next replica in round-robin order.
func (p *Pools) Read() *sql.DB {
	switch len(p.reads) {
	case 0:
		return p.Write
	case 1:
		return p.reads[0]
	default:
		n := p.next.Add(1)
		return p.reads[n%uint64(len(p.reads))]
	}
}

func newPool(ctx context.Context, dsn string, cfg Config) (*sql.DB, error) {
	// otelsql records every query as a child span of the calling request.
	db, err := otelsql.Open("mysql", dsn,
		otelsql.WithAttributes(semconv.DBSystemMySQL),
		otelsql.WithSpanOptions(otelsql.SpanOptions{OmitConnResetSession: true, OmitConnPrepare: true}),
	)
	if err != nil {
		return nil, fmt.Errorf("open: %w", err)
	}

	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxIdleConns)
	db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	db.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return db, nil
}

// Close releases every pool.
func (p *Pools) Close() {
	_ = p.Write.Close()
	for _, read := range p.reads {
		_ = read.Close()
	}
}
