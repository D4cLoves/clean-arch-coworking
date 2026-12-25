package application_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	bookinghttp "github.com/example/coworking/internal/booking/adapters/http"
	"github.com/example/coworking/internal/booking/application"
	"github.com/example/coworking/internal/booking/domain"
	"github.com/example/coworking/internal/booking/infrastructure/memory"
	"github.com/example/coworking/internal/booking/infrastructure/policy"
	"github.com/example/coworking/internal/booking/infrastructure/policy/dummy"
)

type memoryUnitOfWork struct {
	mu   sync.Mutex
	repo application.BookingRepo
}

func (u *memoryUnitOfWork) Execute(ctx context.Context, fn func(application.BookingRepo) error) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	return fn(u.repo)
}

func newBookingService() *application.Service {
	repo := memory.NewBookingRepository()
	uow := &memoryUnitOfWork{repo: repo}
	checker := policy.NewAvailabilityChecker(repo)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return application.NewService(repo, checker, dummy.NewPriceCalculator(), uow, logger)
}

func newInput() application.CreateBookingInput {
	start := time.Now().UTC().Add(24 * time.Hour)
	return application.CreateBookingInput{RoomID: uuid.New(), UserID: uuid.New(), From: start, To: start.Add(time.Hour), IdempotencyKey: "first"}
}

func TestAvailability(t *testing.T) {
	ctx := context.Background()
	svc := newBookingService()
	in := newInput()
	id, err := svc.CreateBooking(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	overlap := in
	overlap.IdempotencyKey = "overlap"
	overlap.From = in.From.Add(30 * time.Minute)
	overlap.To = in.To.Add(30 * time.Minute)
	if _, err := svc.CreateBooking(ctx, overlap); !errors.Is(err, domain.ErrRoomUnavailable) {
		t.Fatalf("pending overlap: %v", err)
	}
	if err := svc.ConfirmPayment(ctx, application.ConfirmPaymentInput{BookingID: id, TransactionID: "tx", IdempotencyKey: "pay"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateBooking(ctx, overlap); !errors.Is(err, domain.ErrRoomUnavailable) {
		t.Fatalf("paid overlap: %v", err)
	}
	adjacent := in
	adjacent.IdempotencyKey = "adjacent"
	adjacent.From, adjacent.To = in.To, in.To.Add(time.Hour)
	if _, err := svc.CreateBooking(ctx, adjacent); err != nil {
		t.Fatalf("adjacent: %v", err)
	}
	other := in
	other.RoomID, other.IdempotencyKey = uuid.New(), "other"
	if _, err := svc.CreateBooking(ctx, other); err != nil {
		t.Fatalf("other room: %v", err)
	}
}

func TestRebookAfterCancellationHTTP(t *testing.T) {
	router := bookinghttp.NewRouter(newBookingService(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	in := newInput()
	post := func(path string, body []byte, want int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body)))
		if w.Code != want {
			t.Fatalf("%s: got %d %s, want %d", path, w.Code, w.Body, want)
		}
		return w
	}
	create := func(key string, want int) uuid.UUID {
		t.Helper()
		body, err := json.Marshal(map[string]any{"room_id": in.RoomID, "user_id": in.UserID, "from": in.From, "to": in.To, "idempotency_key": key})
		if err != nil {
			t.Fatal(err)
		}
		w := post("/bookings", body, want)
		if want != http.StatusCreated {
			return uuid.Nil
		}
		var result struct{ ID uuid.UUID }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.ID == uuid.Nil {
			t.Fatalf("invalid response: %s", w.Body)
		}
		return result.ID
	}
	id := create("first", 201)
	create("second", 409)
	post("/bookings/"+id.String()+"/cancel", nil, 204)
	if create("first", 201) != id {
		t.Fatal("retry lost original ID")
	}
	if create("second", 201) == id {
		t.Fatal("new key reused cancelled ID")
	}
	create("third", 409)
}

func TestConcurrentCreation(t *testing.T) {
	for _, sameKey := range []bool{false, true} {
		t.Run(fmt.Sprintf("sameKey=%t", sameKey), func(t *testing.T) {
			svc := newBookingService()
			in := newInput()
			const n = 24
			type result struct {
				id  uuid.UUID
				err error
			}
			results := make(chan result, n)
			start := make(chan struct{})
			for i := 0; i < n; i++ {
				go func(i int) {
					req := in
					if !sameKey {
						req.IdempotencyKey = fmt.Sprint(i)
					}
					<-start
					id, err := svc.CreateBooking(context.Background(), req)
					results <- result{id, err}
				}(i)
			}
			close(start)
			var winner uuid.UUID
			successes := 0
			for i := 0; i < n; i++ {
				r := <-results
				if !sameKey && errors.Is(r.err, domain.ErrRoomUnavailable) {
					continue
				}
				if r.err != nil || r.id == uuid.Nil {
					t.Fatalf("unexpected result: %+v", r)
				}
				if winner != uuid.Nil && winner != r.id {
					t.Fatal("multiple booking IDs")
				}
				winner = r.id
				successes++
			}
			want := 1
			if sameKey {
				want = n
			}
			if successes != want {
				t.Fatalf("got %d successes, want %d", successes, want)
			}
		})
	}
}
