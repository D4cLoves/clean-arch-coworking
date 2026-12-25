package memory_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/example/coworking/internal/booking/domain"
	"github.com/example/coworking/internal/booking/infrastructure/memory"
)

func TestFindByRoomIDIncludesCancelledAndReturnsSnapshots(t *testing.T) {
	ctx := context.Background()
	repo := memory.NewBookingRepository()
	room := uuid.New()
	start := time.Now().UTC().Add(time.Hour)
	slot := domain.DateRange{From: start, To: start.Add(time.Hour)}
	b, err := domain.NewBooking(room, uuid.New(), slot, domain.NewMoney(100, "USD"))
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, b); err != nil {
		t.Fatal(err)
	}
	before, err := repo.FindByRoomID(ctx, room)
	if err != nil || len(before) != 1 {
		t.Fatalf("before: %v, %v", before, err)
	}
	if err := b.Cancel(); err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(ctx, b); err != nil {
		t.Fatal(err)
	}
	after, err := repo.FindByRoomID(ctx, room)
	if err != nil || len(after) != 1 || after[0].Status() != domain.Cancelled {
		t.Fatalf("after: %v, %v", after, err)
	}
	if before[0].Status() != domain.Pending {
		t.Fatal("previous snapshot changed")
	}
	other, err := repo.FindByRoomID(ctx, uuid.New())
	if err != nil || len(other) != 0 {
		t.Fatalf("other room: %v, %v", other, err)
	}
}
