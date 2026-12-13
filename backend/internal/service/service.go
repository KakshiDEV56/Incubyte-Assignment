package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"eventbooking/internal/domain"
	"eventbooking/internal/repository"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrNotOwner           = errors.New("you can only cancel your own booking")
	ErrEventNotFound      = errors.New("event not found")
	ErrBookingNotFound    = errors.New("booking not found")
	ErrNotAuthenticated   = errors.New("not authenticated")
)

type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string { return e.Message }

type Clock func() time.Time

type Claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type Service struct {
	users    repository.UserRepository
	events   repository.EventRepository
	bookings repository.BookingRepository
	secret   []byte
	now      Clock
}

func New(
	users repository.UserRepository,
	events repository.EventRepository,
	bookings repository.BookingRepository,
	secret string,
	now Clock,
) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{
		users:    users,
		events:   events,
		bookings: bookings,
		secret:   []byte(secret),
		now:      now,
	}
}

type EventInput struct {
	EventCode        string
	Name             string
	Venue            string
	Category         string
	StartsAt         time.Time
	TicketPriceCents int
	SeatsAvailable   int
}

func (s *Service) Register(ctx context.Context, name, email, password string) (domain.User, error) {
	name = strings.TrimSpace(name)
	email = strings.TrimSpace(email)
	if name == "" {
		return domain.User{}, ValidationError{Message: "name is required"}
	}
	if !strings.Contains(email, "@") {
		return domain.User{}, ValidationError{Message: "email must contain @"}
	}
	if len(password) < 8 {
		return domain.User{}, ValidationError{Message: "password must be at least 8 characters"}
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, ValidationError{Message: "password is invalid"}
	}

	user := domain.User{
		ID:           uuid.New(),
		Name:         name,
		Email:        email,
		PasswordHash: string(hash),
		Role:         domain.RoleUser,
		CreatedAt:    s.now().UTC(),
	}
	if err := s.users.Create(ctx, user); err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (s *Service) Login(ctx context.Context, email, password string) (string, domain.User, error) {
	user, err := s.users.GetByEmail(ctx, strings.TrimSpace(email))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return "", domain.User{}, ErrInvalidCredentials
		}
		return "", domain.User{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return "", domain.User{}, ErrInvalidCredentials
	}

	now := s.now().UTC()
	claims := Claims{
		Role: user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID.String(),
			ExpiresAt: jwt.NewNumericDate(now.Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return "", domain.User{}, err
	}
	return token, user, nil
}

func (s *Service) ParseToken(tokenString string) (uuid.UUID, string, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		return s.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || !token.Valid {
		return uuid.Nil, "", ErrNotAuthenticated
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, "", ErrNotAuthenticated
	}
	return id, claims.Role, nil
}

func (s *Service) Me(ctx context.Context, userID uuid.UUID) (domain.User, error) {
	user, err := s.users.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.User{}, ErrNotAuthenticated
		}
		return domain.User{}, err
	}
	return user, nil
}

func (s *Service) EnsureAdmin(ctx context.Context, email, password, name string) error {
	if email == "" || password == "" {
		return nil
	}
	_, err := s.users.GetByEmail(ctx, email)
	if err == nil {
		return nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if strings.TrimSpace(name) == "" {
		name = "Admin"
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	return s.users.Create(ctx, domain.User{
		ID:           uuid.New(),
		Name:         name,
		Email:        email,
		PasswordHash: string(hash),
		Role:         domain.RoleAdmin,
		CreatedAt:    s.now().UTC(),
	})
}

func validateEvent(input EventInput) error {
	if strings.TrimSpace(input.EventCode) == "" {
		return ValidationError{Message: "event_code is required"}
	}
	if strings.TrimSpace(input.Name) == "" {
		return ValidationError{Message: "name is required"}
	}
	if strings.TrimSpace(input.Venue) == "" {
		return ValidationError{Message: "venue is required"}
	}
	if strings.TrimSpace(input.Category) == "" {
		return ValidationError{Message: "category is required"}
	}
	switch input.Category {
	case "concert", "conference", "sports", "theatre":
	default:
		return ValidationError{Message: "category must be concert, conference, sports, or theatre"}
	}
	if input.StartsAt.IsZero() {
		return ValidationError{Message: "starts_at is required"}
	}
	if input.TicketPriceCents < 0 {
		return ValidationError{Message: "ticket_price must be a non-negative number"}
	}
	if input.SeatsAvailable < 0 {
		return ValidationError{Message: "seats_available must be a whole number of at least 0"}
	}
	return nil
}

func normalizeEvent(input EventInput) EventInput {
	input.EventCode = strings.TrimSpace(input.EventCode)
	input.Name = strings.TrimSpace(input.Name)
	input.Venue = strings.TrimSpace(input.Venue)
	input.Category = strings.TrimSpace(input.Category)
	input.StartsAt = input.StartsAt.UTC()
	return input
}

func (s *Service) CreateEvent(ctx context.Context, input EventInput) (domain.Event, error) {
	input = normalizeEvent(input)
	if err := validateEvent(input); err != nil {
		return domain.Event{}, err
	}
	if _, err := s.events.GetByCode(ctx, input.EventCode); err == nil {
		return domain.Event{}, domain.ErrDuplicateEventCode
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.Event{}, err
	}

	event := domain.Event{
		ID:               uuid.New(),
		EventCode:        input.EventCode,
		Name:             input.Name,
		Venue:            input.Venue,
		Category:         input.Category,
		StartsAt:         input.StartsAt,
		TicketPriceCents: input.TicketPriceCents,
		SeatsAvailable:   input.SeatsAvailable,
		CreatedAt:        s.now().UTC(),
	}
	if err := s.events.Create(ctx, event); err != nil {
		return domain.Event{}, err
	}
	return event, nil
}

func (s *Service) ListUpcoming(ctx context.Context) ([]domain.Event, error) {
	return s.events.ListUpcoming(ctx, s.now().UTC())
}

func (s *Service) SearchEvents(ctx context.Context, query domain.EventQuery) ([]domain.Event, error) {
	return s.events.Search(ctx, query, s.now().UTC())
}

func (s *Service) UpdateEvent(ctx context.Context, id uuid.UUID, input EventInput) (domain.Event, error) {
	input = normalizeEvent(input)
	if err := validateEvent(input); err != nil {
		return domain.Event{}, err
	}
	existing, err := s.events.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Event{}, ErrEventNotFound
		}
		return domain.Event{}, err
	}
	if other, err := s.events.GetByCode(ctx, input.EventCode); err == nil && other.ID != id {
		return domain.Event{}, domain.ErrDuplicateEventCode
	} else if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return domain.Event{}, err
	}

	existing.EventCode = input.EventCode
	existing.Name = input.Name
	existing.Venue = input.Venue
	existing.Category = input.Category
	existing.StartsAt = input.StartsAt
	existing.TicketPriceCents = input.TicketPriceCents
	existing.SeatsAvailable = input.SeatsAvailable
	if err := s.events.Update(ctx, existing); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Event{}, ErrEventNotFound
		}
		return domain.Event{}, err
	}
	return existing, nil
}

func (s *Service) DeleteEvent(ctx context.Context, id uuid.UUID) error {
	if _, err := s.events.GetByID(ctx, id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ErrEventNotFound
		}
		return err
	}
	hasBookings, err := s.events.HasBookings(ctx, id)
	if err != nil {
		return err
	}
	if hasBookings {
		return domain.ErrEventHasBookings
	}
	if err := s.events.Delete(ctx, id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ErrEventNotFound
		}
		return err
	}
	return nil
}

func (s *Service) AddSeats(ctx context.Context, id uuid.UUID, seats int) (domain.Event, error) {
	if seats < 1 {
		return domain.Event{}, ValidationError{Message: "seats must be a whole number of at least 1"}
	}
	event, err := s.events.AddSeats(ctx, id, seats)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Event{}, ErrEventNotFound
		}
		return domain.Event{}, err
	}
	return event, nil
}

func (s *Service) Book(ctx context.Context, userID, eventID uuid.UUID, tickets int) (domain.Booking, error) {
	if tickets < 1 {
		return domain.Booking{}, ValidationError{Message: "tickets must be a whole number of at least 1"}
	}

	event, err := s.events.GetByID(ctx, eventID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Booking{}, ErrEventNotFound
		}
		return domain.Booking{}, err
	}
	now := s.now().UTC()
	if !event.StartsAt.After(now) {
		return domain.Booking{}, domain.ErrEventStarted
	}
	if tickets > event.SeatsAvailable {
		return domain.Booking{}, domain.ErrNotEnoughSeats
	}

	booking, err := s.bookings.Book(ctx, userID, eventID, tickets, now)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Booking{}, ErrEventNotFound
		}
		return domain.Booking{}, err
	}
	return booking, nil
}

func (s *Service) ListMyBookings(ctx context.Context, userID uuid.UUID) ([]domain.Booking, error) {
	return s.bookings.ListByUser(ctx, userID)
}

func (s *Service) CancelBooking(ctx context.Context, userID, bookingID uuid.UUID) (domain.Booking, error) {
	booking, err := s.bookings.GetByID(ctx, bookingID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Booking{}, ErrBookingNotFound
		}
		return domain.Booking{}, err
	}
	if booking.UserID != userID {
		return domain.Booking{}, ErrNotOwner
	}
	if booking.Status == domain.StatusCancelled {
		return domain.Booking{}, domain.ErrAlreadyCancelled
	}
	if !booking.StartsAt.After(s.now().UTC()) {
		return domain.Booking{}, domain.ErrEventStarted
	}

	cancelled, err := s.bookings.Cancel(ctx, bookingID, s.now().UTC())
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Booking{}, ErrBookingNotFound
		}
		return domain.Booking{}, err
	}
	return cancelled, nil
}
