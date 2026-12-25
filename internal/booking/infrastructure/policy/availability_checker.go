package policy

import (
	"context"

	"github.com/google/uuid"

	"github.com/example/coworking/internal/booking/domain"
)

type BookingReader interface {
	FindByRoomID(ctx context.Context, roomID uuid.UUID) ([]*domain.Booking, error)
}

type AvailabilityChecker struct {
	repo BookingReader
}

func NewAvailabilityChecker(repo BookingReader) *AvailabilityChecker {
	return &AvailabilityChecker{repo: repo}
}

func (a *AvailabilityChecker) CheckAvailability(ctx context.Context, roomID uuid.UUID, slot domain.DateRange) error {
	bookings, err := a.repo.FindByRoomID(ctx, roomID)
	if err != nil {
		return err
	}
	for _, b := range bookings {
		if b.Status() == domain.Cancelled {
			continue
		}
		if b.Slot().IsOverlapping(slot) {
			return domain.ErrRoomUnavailable
		}
	}
	return nil
}
