package dummy

import (
	"context"

	"github.com/google/uuid"

	"github.com/example/coworking/internal/booking/domain"
)

// TODO: implement real event bus (e.g. NATS, RabbitMQ) for cross-service communication.
type EventBus struct{}

func (EventBus) Publish(ctx context.Context, id uuid.UUID, event domain.Event) error {
	return nil
}

func NewEventBus() EventBus {
	return EventBus{}
}
