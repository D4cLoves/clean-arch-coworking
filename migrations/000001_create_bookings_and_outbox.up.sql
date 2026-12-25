BEGIN;

CREATE TABLE bookings (
    id uuid PRIMARY KEY,
    room_id uuid NOT NULL,
    user_id uuid NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL,
    price_amount bigint NOT NULL,
    price_currency text NOT NULL,
    -- Matches domain.BookingStatus: 0 = Pending, 1 = Paid, 2 = Cancelled.
    status smallint NOT NULL DEFAULT 0,
    idempotency_key text NOT NULL DEFAULT '',
    transaction_id text NOT NULL DEFAULT '',

    CONSTRAINT bookings_valid_slot CHECK (starts_at <= ends_at),
    CONSTRAINT bookings_valid_status CHECK (status IN (0, 1, 2))
);

CREATE INDEX bookings_room_id_idx ON bookings (room_id);

CREATE UNIQUE INDEX bookings_idempotency_key_uidx
    ON bookings (idempotency_key)
    WHERE idempotency_key <> '';

CREATE TABLE outbox_events (
    id uuid PRIMARY KEY,
    event_type text NOT NULL,
    event_data jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz,
    attempts integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),

    CONSTRAINT outbox_events_nonnegative_attempts CHECK (attempts >= 0)
);

CREATE INDEX outbox_events_pending_idx
    ON outbox_events (next_attempt_at, created_at, id)
    WHERE published_at IS NULL;

COMMIT;
