// Package application holds the example module's use cases, one per file.
package application

import (
	"context"
	"time"

	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain"
)

// Clock supplies time so use cases stay deterministic and testable.
type Clock interface {
	Now() time.Time
}

// EventPublisher records domain events; the production adapter writes
// outbox rows inside the caller's transaction.
type EventPublisher interface {
	Publish(ctx context.Context, events []domain.Event) error
}

// UnitOfWork runs fn atomically; the platform TxManager satisfies it.
type UnitOfWork interface {
	WithinTransaction(ctx context.Context, fn func(ctx context.Context) error) error
}
