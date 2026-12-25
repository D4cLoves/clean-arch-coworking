package policy_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/example/coworking/internal/booking/domain"
	"github.com/example/coworking/internal/booking/infrastructure/policy"
)

type failingReader struct{ err error }

func (r failingReader) FindByRoomID(context.Context, uuid.UUID) ([]*domain.Booking, error) {
	return nil, r.err
}

func TestAvailabilityReturnsReadError(t *testing.T) {
	readErr := errors.New("cannot read bookings")
	checker := policy.NewAvailabilityChecker(failingReader{err: readErr})
	err := checker.CheckAvailability(context.Background(), uuid.New(), domain.DateRange{})
	if !errors.Is(err, readErr) {
		t.Fatalf("expected read error, got %v", err)
	}
}
