package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/example/coworking/internal/booking/domain"
)

type BookingRepository struct {
	db DBTX
}

func NewBookingRepository(dbtx DBTX) *BookingRepository {
	return &BookingRepository{
		db: dbtx,
	}
}

type bookingRow struct {
	ID             uuid.UUID
	RoomID         uuid.UUID
	UserID         uuid.UUID
	StartsAt       time.Time
	EndsAt         time.Time
	PriceAmount    int64
	PriceCurrency  string
	Status         domain.BookingStatus
	IdempotencyKey string
	TransactionID  string
}

const bookingColumns = `
    id, room_id, user_id, starts_at, ends_at,
    price_amount, price_currency, status, idempotency_key, transaction_id`

func (r *BookingRepository) FindByRoomID(ctx context.Context, roomID uuid.UUID) ([]*domain.Booking, error) {
	if roomID == uuid.Nil {
		return nil, errors.New("room ID is required")
	}

	const query = "SELECT " + bookingColumns + " FROM bookings WHERE room_id = $1"
	rows, err := r.db.Query(ctx, query, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var bookings []*domain.Booking
	for rows.Next() {
		booking, err := scanBooking(rows)
		if err != nil {
			return nil, err
		}
		bookings = append(bookings, booking)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return bookings, nil
}

func (r *BookingRepository) Save(ctx context.Context, booking *domain.Booking) error {
	if booking == nil {
		return errors.New("booking is nil")
	}

	// Only a pending booking can transition to paid or cancelled.
	const query = `
        INSERT INTO bookings (` + bookingColumns + `)
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
        ON CONFLICT (id) DO UPDATE SET
            status = EXCLUDED.status,
            transaction_id = EXCLUDED.transaction_id
        WHERE bookings.status = $11`

	slot := booking.Slot()
	price := booking.Price()
	result, err := r.db.Exec(ctx, query,
		booking.ID(), booking.RoomID(), booking.UserID(),
		slot.From, slot.To, price.Amount, price.Currency,
		booking.Status(), booking.IdempotencyKey(), booking.TransactionID(),
		domain.Pending,
	)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return domain.ErrWrongState
	}
	return nil
}

func (r *BookingRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.Booking, error) {
	const query = "SELECT " + bookingColumns + " FROM bookings WHERE id = $1"
	return scanBooking(r.db.QueryRow(ctx, query, id))
}

func (r *BookingRepository) FindByIdempotencyKey(ctx context.Context, key string) (*domain.Booking, error) {
	if key == "" {
		return nil, domain.ErrBookingNotFound
	}
	const query = "SELECT " + bookingColumns + " FROM bookings WHERE idempotency_key = $1"
	return scanBooking(r.db.QueryRow(ctx, query, key))
}

func scanBooking(source pgx.Row) (*domain.Booking, error) {
	var row bookingRow
	err := source.Scan(
		&row.ID, &row.RoomID, &row.UserID,
		&row.StartsAt, &row.EndsAt, &row.PriceAmount, &row.PriceCurrency,
		&row.Status, &row.IdempotencyKey, &row.TransactionID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrBookingNotFound
	}
	if err != nil {
		return nil, err
	}
	return row.toDomain()
}

func (r bookingRow) toDomain() (*domain.Booking, error) {
	slot, err := domain.NewDateRange(r.StartsAt, r.EndsAt)
	if err != nil {
		return nil, err
	}

	return domain.RestoreBooking(
		r.ID,
		r.RoomID,
		r.UserID,
		slot,
		domain.NewMoney(r.PriceAmount, r.PriceCurrency),
		r.Status,
		r.IdempotencyKey,
		r.TransactionID,
	), nil
}
