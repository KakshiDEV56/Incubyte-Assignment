CREATE TABLE users (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('user', 'admin')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE events (
    id UUID PRIMARY KEY,
    event_code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    venue TEXT NOT NULL,
    category TEXT NOT NULL CHECK (category IN ('concert', 'conference', 'sports', 'theatre')),
    starts_at TIMESTAMPTZ NOT NULL,
    ticket_price_cents INTEGER NOT NULL CHECK (ticket_price_cents >= 0),
    seats_available INTEGER NOT NULL CHECK (seats_available >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE bookings (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users (id),
    event_id UUID NOT NULL REFERENCES events (id),
    tickets INTEGER NOT NULL CHECK (tickets >= 1),
    total_price_cents INTEGER NOT NULL CHECK (total_price_cents >= 0),
    booked_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    status TEXT NOT NULL CHECK (status IN ('confirmed', 'cancelled'))
);

CREATE INDEX bookings_user_id_idx ON bookings (user_id);
