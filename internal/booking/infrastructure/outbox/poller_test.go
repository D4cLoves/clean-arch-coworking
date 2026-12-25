package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/example/coworking/internal/booking/domain"
)

type testBus struct {
	ids      []uuid.UUID
	failNext bool
}

func (b *testBus) Publish(_ context.Context, id uuid.UUID, _ domain.Event) error {
	b.ids = append(b.ids, id)
	if b.failNext {
		b.failNext = false
		return errors.New("bus unavailable")
	}
	return nil
}

type testTx struct {
	pgx.Tx
	queries []string
	ids     []uuid.UUID
	err     error
}

func (tx *testTx) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	tx.queries = append(tx.queries, query)
	tx.ids = append(tx.ids, args[0].(uuid.UUID))
	return pgconn.NewCommandTag("UPDATE 1"), tx.err
}

func TestProcessEventsRetriesOnlyFailures(t *testing.T) {
	events := []*OutboxEvent{
		{ID: uuid.New(), EventType: "RoomBooked", EventData: json.RawMessage("{}")},
		{ID: uuid.New(), EventType: "Unknown"},
		{ID: uuid.New(), EventType: "BookingCancelled", EventData: json.RawMessage("{}")},
	}
	bus := &testBus{failNext: true}
	p := &OutboxPoller{bus: bus}
	tx := &testTx{}
	if err := p.processEvents(t.Context(), tx, events); err != nil {
		t.Fatal(err)
	}
	if len(bus.ids) != 2 || len(tx.queries) != 3 {
		t.Fatalf("publish calls = %d, updates = %d", len(bus.ids), len(tx.queries))
	}
	for i, want := range []string{queryUpdateRetry, queryUpdateRetry, queryMarkPublished} {
		if tx.queries[i] != want || tx.ids[i] != events[i].ID {
			t.Errorf("wrong update for event %d", i)
		}
	}
}

func TestProcessEventsReturnsUpdateError(t *testing.T) {
	for _, fail := range []bool{true, false} {
		p := &OutboxPoller{bus: &testBus{failNext: fail}}
		tx := &testTx{err: errors.New("update failed")}
		events := []*OutboxEvent{{ID: uuid.New(), EventType: "RoomBooked", EventData: json.RawMessage("{}")}}
		if err := p.processEvents(t.Context(), tx, events); !errors.Is(err, tx.err) {
			t.Fatalf("expected update error, got %v", err)
		}
	}
}

func TestCalculateBackoff(t *testing.T) {
	for attempts, seconds := range map[int]int{0: 1, 1: 2, 2: 4, 8: 256, 9: 300, 100: 300} {
		if got := calculateBackoff(attempts); got != time.Duration(seconds)*time.Second {
			t.Errorf("attempts %d: got %v", attempts, got)
		}
	}
}

func TestRetryUsesSameOutboxID(t *testing.T) {
	id := uuid.New()
	bus := &testBus{failNext: true}
	p := &OutboxPoller{bus: bus}
	for attempt, want := range []string{queryUpdateRetry, queryMarkPublished} {
		tx := &testTx{}
		event := &OutboxEvent{ID: id, EventType: "RoomBooked", EventData: json.RawMessage("{}"), Attempts: attempt}
		if err := p.processEvents(t.Context(), tx, []*OutboxEvent{event}); err != nil {
			t.Fatal(err)
		}
		if len(tx.queries) != 1 || tx.queries[0] != want || tx.ids[0] != id {
			t.Fatalf("unexpected update on attempt %d", attempt+1)
		}
	}
	if len(bus.ids) != 2 || bus.ids[0] != id || bus.ids[1] != id {
		t.Fatalf("expected outbox ID %s twice, got %v", id, bus.ids)
	}
}
