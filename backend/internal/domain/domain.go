package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const (
	RoleUser  = "user"
	RoleAdmin = "admin"

	StatusConfirmed = "confirmed"
	StatusCancelled = "cancelled"
)

var (
	ErrNotFound           = errors.New("not found")
	ErrDuplicateEmail     = errors.New("email already registered")
	ErrDuplicateEventCode = errors.New("event code already exists")
	ErrEventHasBookings   = errors.New("event has bookings")
	ErrNotEnoughSeats     = errors.New("not enough seats available")
	ErrEventStarted       = errors.New("event has already started")
	ErrAlreadyCancelled   = errors.New("booking is already cancelled")
)

type User struct {
	ID           uuid.UUID
	Name         string
	Email        string
	PasswordHash string
	Role         string
	CreatedAt    time.Time
}

type Event struct {
	ID               uuid.UUID
	EventCode        string
	Name             string
	Venue            string
	Category         string
	StartsAt         time.Time
	TicketPriceCents int
	SeatsAvailable   int
	CreatedAt        time.Time
}

type Booking struct {
	ID              uuid.UUID
	UserID          uuid.UUID
	EventID         uuid.UUID
	EventName       string
	Tickets         int
	TotalPriceCents int
	BookedAt        time.Time
	Status          string
	StartsAt        time.Time
}

type EventQuery struct {
	Name          string
	Venue         string
	Category      string
	From          *time.Time
	To            *time.Time
	MinPriceCents *int
	MaxPriceCents *int
}
