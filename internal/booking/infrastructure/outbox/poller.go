package outbox

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/example/coworking/internal/booking/application"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	querySelectPending = `
	SELECT id, event_type, event_data, attempts
	FROM outbox_events
	WHERE published_at IS NULL
  AND next_attempt_at <= NOW()
	ORDER BY created_at
	LIMIT 100
	FOR UPDATE SKIP LOCKED;
	`
	queryUpdateRetry = `
    UPDATE outbox_events
    SET attempts = attempts + 1,
        next_attempt_at = $2
    WHERE id = $1
		`
	queryMarkPublished = `
    UPDATE outbox_events
    SET published_at = NOW()
    WHERE id = $1
`
)

type OutboxPoller struct {
	pool     *pgxpool.Pool
	bus      application.EventBus
	interval time.Duration
}

func NewOutboxPoller(
	pool *pgxpool.Pool,
	bus application.EventBus,
	interval time.Duration,
) *OutboxPoller {
	return &OutboxPoller{
		pool:     pool,
		bus:      bus,
		interval: interval,
	}
}

func (p *OutboxPoller) Run(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			if ctx.Err() != nil {
				return
			}

			batchCtx, cancel := context.WithTimeout(
				context.WithoutCancel(ctx),
				30*time.Second,
			)

			err := p.processBatch(batchCtx)
			cancel()

			if err != nil {
				slog.Error("failed to process outbox batch", "error", err)
			}
		}
	}
}

func (p *OutboxPoller) processBatch(ctx context.Context) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}

	defer tx.Rollback(ctx)

	events, err := fetchPending(ctx, tx, querySelectPending)
	if err != nil {
		return err
	}

	if err := p.processEvents(ctx, tx, events); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (p *OutboxPoller) processEvents(ctx context.Context, tx pgx.Tx, events []*OutboxEvent) error {
	for _, event := range events {
		result, err := event.ToDomain()
		if err == nil {
			err = p.bus.Publish(ctx, event.ID, result)
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("outbox event failed", "event_id", event.ID, "error", err)
			if err := scheduleRetry(ctx, tx, event); err != nil {
				return err
			}
			continue
		}

		if err := markPublished(ctx, tx, event.ID); err != nil {
			return err
		}
	}
	return nil
}

func fetchPending(ctx context.Context, tx pgx.Tx, query string) ([]*OutboxEvent, error) {
	events, err := tx.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer events.Close()

	var result []*OutboxEvent

	for events.Next() {
		var event OutboxEvent

		err := events.Scan(
			&event.ID,
			&event.EventType,
			&event.EventData,
			&event.Attempts,
		)
		if err != nil {
			return nil, err
		}

		result = append(result, &event)
	}

	if err := events.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func scheduleRetry(ctx context.Context, tx pgx.Tx, event *OutboxEvent) error {
	delay := calculateBackoff(event.Attempts)
	nextAttempt := time.Now().Add(delay)

	_, err := tx.Exec(ctx, queryUpdateRetry, event.ID, nextAttempt)
	return err

}

func calculateBackoff(attempts int) time.Duration {
	if attempts >= 9 {
		return 5 * time.Minute
	}

	return time.Second * (1 << attempts)
}

func markPublished(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, queryMarkPublished, id)
	return err
}
