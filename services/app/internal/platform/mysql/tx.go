package mysql

import (
	"context"
	"database/sql"
	"fmt"
)

type txContextKey struct{}

// TxManager runs callbacks inside a single transaction, which is what makes
// the outbox pattern atomic: state change and event row commit together.
// Transactions always run on the primary pool.
type TxManager struct {
	db *sql.DB
}

// NewTxManager builds the manager on the write pool.
func NewTxManager(write *sql.DB) *TxManager {
	return &TxManager{db: write}
}

// WithinTransaction runs fn inside a transaction: rollback on error or
// panic, commit otherwise. The context passed to fn carries the tx so
// repository calls join it via TxFromContext.
//
// Nesting-aware: when the context already carries a transaction, fn joins
// the outer one instead of opening a second, independently-committing one.
func (m *TxManager) WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, active := TxFromContext(ctx); active {
		return fn(ctx)
	}

	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: begin tx: %w", err)
	}

	// A panic mid-transaction must never leak an open tx.
	defer func() {
		if r := recover(); r != nil {
			_ = tx.Rollback()
			panic(r)
		}
	}()

	if err := fn(withTx(ctx, tx)); err != nil {
		_ = tx.Rollback()
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("mysql: commit tx: %w", err)
	}
	return nil
}

func withTx(ctx context.Context, tx *sql.Tx) context.Context {
	return context.WithValue(ctx, txContextKey{}, tx)
}

// TxFromContext returns the active transaction, if any. Repositories use it
// to pick the tx over the pool so writes join the current unit of work.
func TxFromContext(ctx context.Context) (*sql.Tx, bool) {
	tx, ok := ctx.Value(txContextKey{}).(*sql.Tx)
	return tx, ok
}
