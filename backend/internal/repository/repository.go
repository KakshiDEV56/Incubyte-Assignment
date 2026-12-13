package repository

import (
	"context"
	"time"

	"eventbooking/internal/domain"

	"github.com/google/uuid"
)

type UserRepository interface {
	Create(ctx context.Context, user domain.User) error
	GetByEmail(ctx context.Context, email string) (domain.User, error)
	GetByID(ctx context.Context, id uuid.UUID) (domain.User, error)
}

type EventRepository interface {
	Create(ctx context.Context, event domain.Event) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.Event, error)
	GetByCode(ctx context.Context, code string) (domain.Event, error)
	ListUpcoming(ctx context.Context, now time.Time) ([]domain.Event, error)
	Search(ctx context.Context, query domain.EventQuery, now time.Time) ([]domain.Event, error)
	Update(ctx context.Context, event domain.Event) error
	Delete(ctx context.Context, id uuid.UUID) error
	HasBookings(ctx context.Context, eventID uuid.UUID) (bool, error)
	AddSeats(ctx context.Context, id uuid.UUID, seats int) (domain.Event, error)
}

type BookingRepository interface {
	Book(ctx context.Context, userID uuid.UUID, eventID uuid.UUID, tickets int, now time.Time) (domain.Booking, error)
	GetByID(ctx context.Context, id uuid.UUID) (domain.Booking, error)
	ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.Booking, error)
	Cancel(ctx context.Context, id uuid.UUID, now time.Time) (domain.Booking, error)
}
