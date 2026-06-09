package infrastructure

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"

	db "github.com/developernajib/lynk-rest/services/app/internal/gen/db"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/domain"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/nats"
)

// envelope is the wire format on the bus. Fat events plus the traceparent
// captured at write time, so one trace spans request, outbox, bus, consumer.
type envelope struct {
	Event       string    `json:"event"`
	OccurredAt  time.Time `json:"occurred_at"`
	Traceparent string    `json:"traceparent,omitempty"`
	Data        any       `json:"data"`
}

// OutboxPublisher implements application.EventPublisher by inserting rows in
// the CALLER's transaction: state change and event commit together.
type OutboxPublisher struct {
	pools *mysql.Pools
}

// NewOutboxPublisher builds the publisher.
func NewOutboxPublisher(pools *mysql.Pools) *OutboxPublisher {
	return &OutboxPublisher{pools: pools}
}

// Publish writes one outbox row per event.
func (p *OutboxPublisher) Publish(ctx context.Context, events []domain.Event) error {
	if len(events) == 0 {
		return nil
	}

	querier := db.New(p.pools.Write)
	if tx, ok := mysql.TxFromContext(ctx); ok {
		querier = db.New(tx)
	}

	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	traceparent := carrier.Get("traceparent")

	for _, event := range events {
		payload, err := json.Marshal(envelope{
			Event:       event.Subject(),
			OccurredAt:  time.Now(),
			Traceparent: traceparent,
			Data:        event,
		})
		if err != nil {
			return fmt.Errorf("example: marshal event %s: %w", event.Subject(), err)
		}

		err = querier.InsertOutboxEvent(ctx, db.InsertOutboxEventParams{
			Subject:    event.Subject(),
			Payload:    payload,
			OccurredAt: time.Now(),
		})
		if err != nil {
			return fmt.Errorf("example: insert outbox event: %w", err)
		}
	}
	return nil
}

const (
	relayBatchSize = 100
	relayInterval  = time.Second
)

// OutboxRelay moves committed outbox rows onto JetStream: claim with
// FOR UPDATE SKIP LOCKED, publish, mark. At-least-once delivery.
type OutboxRelay struct {
	txManager *mysql.TxManager
	bus       *nats.Connection
	log       zerolog.Logger
}

// NewOutboxRelay builds the relay.
func NewOutboxRelay(txManager *mysql.TxManager, bus *nats.Connection, log zerolog.Logger) *OutboxRelay {
	return &OutboxRelay{txManager: txManager, bus: bus, log: log}
}

// Run ticks until ctx is cancelled; wired as a worker runner.
func (r *OutboxRelay) Run(ctx context.Context) error {
	ticker := time.NewTicker(relayInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := r.relayBatch(ctx); err != nil && ctx.Err() == nil {
				r.log.Error().Err(err).Msg("example outbox relay batch failed")
			}
		}
	}
}

// relayBatch runs one claim-publish-mark cycle in a single transaction so
// the SKIP LOCKED row locks hold until the marks commit.
func (r *OutboxRelay) relayBatch(ctx context.Context) error {
	return r.txManager.WithinTransaction(ctx, func(ctx context.Context) error {
		tx, _ := mysql.TxFromContext(ctx)
		querier := db.New(tx)

		events, err := querier.ClaimUnpublishedOutboxEvents(ctx, relayBatchSize)
		if err != nil {
			return fmt.Errorf("claim outbox events: %w", err)
		}

		for _, event := range events {
			if _, err := r.bus.JetStream.Publish(ctx, event.Subject, event.Payload); err != nil {
				return fmt.Errorf("publish %s: %w", event.Subject, err)
			}
			err = querier.MarkOutboxEventPublished(ctx, db.MarkOutboxEventPublishedParams{
				PublishedAt: sql.NullTime{Time: time.Now(), Valid: true},
				ID:          event.ID,
			})
			if err != nil {
				return fmt.Errorf("mark published: %w", err)
			}
		}
		return nil
	})
}
