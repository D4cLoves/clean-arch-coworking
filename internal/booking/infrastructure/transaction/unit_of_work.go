package transaction

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/coworking/internal/booking/application"
	"github.com/example/coworking/internal/booking/domain"
	"github.com/example/coworking/internal/booking/infrastructure/outbox"
	"github.com/example/coworking/internal/booking/infrastructure/postgres"
)

type unitOfWork struct {
	pool *pgxpool.Pool
}

func NewUnitOfWork(pool *pgxpool.Pool) application.UnitOfWork {
	return &unitOfWork{
		pool: pool,
	}
}

func (u *unitOfWork) Execute(ctx context.Context, fn func(application.BookingRepo) error) error {
	tx, err := u.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))

	repo := &transactionalRepo{
		BookingRepo: postgres.NewBookingRepository(tx),
		eventStore:  outbox.NewEventStore(tx),
	}

	if err := fn(repo); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

type transactionalRepo struct {
	application.BookingRepo
	eventStore application.EventStore
}

func (r *transactionalRepo) Save(ctx context.Context, booking *domain.Booking) error {
	if err := r.BookingRepo.Save(ctx, booking); err != nil {
		return err
	}

	return r.eventStore.SaveEvents(ctx, booking.PullEvents())
}
