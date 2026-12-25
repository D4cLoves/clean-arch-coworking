package outbox

import (
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/example/coworking/internal/booking/domain"
)

type OutboxEvent struct {
	ID        uuid.UUID
	EventType string
	EventData json.RawMessage
	Attempts  int
}

func getEventType(event domain.Event) string {
	switch event.(type) {
	case domain.RoomBooked:
		return "RoomBooked"
	case domain.BookingConfirmed:
		return "BookingConfirmed"
	case domain.BookingCancelled:
		return "BookingCancelled"
	default:
		return "Unknown"
	}
}

func (e *OutboxEvent) ToDomain() (domain.Event, error) {
	var event domain.Event

	switch e.EventType {
	case "RoomBooked":
		event = &domain.RoomBooked{}
	case "BookingConfirmed":
		event = &domain.BookingConfirmed{}
	case "BookingCancelled":
		event = &domain.BookingCancelled{}
	default:
		return nil, fmt.Errorf("unknown event type: %s", e.EventType)
	}

	if err := json.Unmarshal(e.EventData, event); err != nil {
		return nil, err
	}

	return event, nil
}
