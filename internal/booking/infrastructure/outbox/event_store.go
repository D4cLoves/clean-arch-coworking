package outbox

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/example/coworking/internal/booking/application"
	"github.com/example/coworking/internal/booking/domain"
)

type EventStore struct {
	tx pgx.Tx
}

func NewEventStore(tx pgx.Tx) application.EventStore {
	return &EventStore{
		tx: tx,
	}
}

func (s *EventStore) SaveEvents(ctx context.Context, events []domain.Event) error {
	const query = `
	insert into outbox_events (id, event_type, event_data)
	values ($1, $2, $3)
	`

	for _, event := range events {
		data, err := json.Marshal(event)
		if err != nil {
			return err
		}

		if _, err := s.tx.Exec(ctx, query, uuid.New(), getEventType(event), data); err != nil {
			return err
		}
	}

	return nil
}

