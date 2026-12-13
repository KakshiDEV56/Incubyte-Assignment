package service_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"eventbooking/internal/domain"
	"eventbooking/internal/service"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type fakeRepo struct {
	mu        sync.Mutex
	users     map[uuid.UUID]domain.User
	byEmail   map[string]uuid.UUID
	events    map[uuid.UUID]domain.Event
	bookings  map[uuid.UUID]domain.Booking
	bookCalls int
}

func newFake() *fakeRepo {
	return &fakeRepo{
		users:    map[uuid.UUID]domain.User{},
		byEmail:  map[string]uuid.UUID{},
		events:   map[uuid.UUID]domain.Event{},
		bookings: map[uuid.UUID]domain.Booking{},
	}
}

func (f *fakeRepo) Create(ctx context.Context, user domain.User) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.byEmail[user.Email]; exists {
		return domain.ErrDuplicateEmail
	}
	f.users[user.ID] = user
	f.byEmail[user.Email] = user.ID
	return nil
}

func (f *fakeRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.byEmail[email]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return f.users[id], nil
}

func (f *fakeRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	user, ok := f.users[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return user, nil
}

type fakeEvents struct{ *fakeRepo }
type fakeBookings struct{ *fakeRepo }

func (f fakeEvents) Create(ctx context.Context, event domain.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, existing := range f.events {
		if existing.EventCode == event.EventCode {
			return domain.ErrDuplicateEventCode
		}
	}
	f.events[event.ID] = event
	return nil
}

func (f fakeEvents) GetByID(ctx context.Context, id uuid.UUID) (domain.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	event, ok := f.events[id]
	if !ok {
		return domain.Event{}, domain.ErrNotFound
	}
	return event, nil
}

func (f fakeEvents) GetByCode(ctx context.Context, code string) (domain.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, event := range f.events {
		if event.EventCode == code {
			return event, nil
		}
	}
	return domain.Event{}, domain.ErrNotFound
}

func (f fakeEvents) ListUpcoming(ctx context.Context, now time.Time) ([]domain.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]domain.Event, 0)
	for _, event := range f.events {
		if event.StartsAt.After(now) {
			out = append(out, event)
		}
	}
	return out, nil
}

func (f fakeEvents) Search(ctx context.Context, query domain.EventQuery, now time.Time) ([]domain.Event, error) {
	return f.ListUpcoming(ctx, now)
}

func (f fakeEvents) Update(ctx context.Context, event domain.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.events[event.ID]; !ok {
		return domain.ErrNotFound
	}
	for _, existing := range f.events {
		if existing.EventCode == event.EventCode && existing.ID != event.ID {
			return domain.ErrDuplicateEventCode
		}
	}
	f.events[event.ID] = event
	return nil
}

func (f fakeEvents) Delete(ctx context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.events[id]; !ok {
		return domain.ErrNotFound
	}
	delete(f.events, id)
	return nil
}

func (f fakeEvents) HasBookings(ctx context.Context, eventID uuid.UUID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, booking := range f.bookings {
		if booking.EventID == eventID {
			return true, nil
		}
	}
	return false, nil
}

func (f fakeEvents) AddSeats(ctx context.Context, id uuid.UUID, seats int) (domain.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	event, ok := f.events[id]
	if !ok {
		return domain.Event{}, domain.ErrNotFound
	}
	event.SeatsAvailable += seats
	f.events[id] = event
	return event, nil
}

func (f fakeBookings) Book(ctx context.Context, userID uuid.UUID, eventID uuid.UUID, tickets int, now time.Time) (domain.Booking, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bookCalls++
	event, ok := f.events[eventID]
	if !ok {
		return domain.Booking{}, domain.ErrNotFound
	}
	if !event.StartsAt.After(now) {
		return domain.Booking{}, domain.ErrEventStarted
	}
	if tickets > event.SeatsAvailable {
		return domain.Booking{}, domain.ErrNotEnoughSeats
	}
	booking := domain.Booking{
		ID:              uuid.New(),
		UserID:          userID,
		EventID:         eventID,
		EventName:       event.Name,
		Tickets:         tickets,
		TotalPriceCents: event.TicketPriceCents * tickets,
		BookedAt:        now,
		Status:          domain.StatusConfirmed,
		StartsAt:        event.StartsAt,
	}
	event.SeatsAvailable -= tickets
	f.events[eventID] = event
	f.bookings[booking.ID] = booking
	return booking, nil
}

func (f fakeBookings) GetByID(ctx context.Context, id uuid.UUID) (domain.Booking, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	booking, ok := f.bookings[id]
	if !ok {
		return domain.Booking{}, domain.ErrNotFound
	}
	if event, ok := f.events[booking.EventID]; ok {
		booking.EventName = event.Name
		booking.StartsAt = event.StartsAt
	}
	return booking, nil
}

func (f fakeBookings) ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.Booking, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]domain.Booking, 0)
	for _, booking := range f.bookings {
		if booking.UserID == userID {
			out = append(out, booking)
		}
	}
	return out, nil
}

func (f fakeBookings) Cancel(ctx context.Context, id uuid.UUID, now time.Time) (domain.Booking, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	booking, ok := f.bookings[id]
	if !ok {
		return domain.Booking{}, domain.ErrNotFound
	}
	if booking.Status == domain.StatusCancelled {
		return domain.Booking{}, domain.ErrAlreadyCancelled
	}
	event, ok := f.events[booking.EventID]
	if !ok {
		return domain.Booking{}, domain.ErrNotFound
	}
	if !event.StartsAt.After(now) {
		return domain.Booking{}, domain.ErrEventStarted
	}
	booking.Status = domain.StatusCancelled
	booking.EventName = event.Name
	booking.StartsAt = event.StartsAt
	event.SeatsAvailable += booking.Tickets
	f.events[event.ID] = event
	f.bookings[id] = booking
	return booking, nil
}

type harness struct {
	repo *fakeRepo
	svc  *service.Service
	now  time.Time
}

func newHarness() *harness {
	repo := newFake()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	h := &harness{repo: repo, now: now}
	h.svc = service.New(repo, fakeEvents{repo}, fakeBookings{repo}, "test-secret", func() time.Time { return h.now })
	return h
}

func (h *harness) mustUser(t *testing.T, email string) domain.User {
	t.Helper()
	user, err := h.svc.Register(context.Background(), "Pat", email, "password1")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	return user
}

func (h *harness) mustEvent(t *testing.T, code string, seats int, starts time.Time, priceCents int) domain.Event {
	t.Helper()
	event, err := h.svc.CreateEvent(context.Background(), service.EventInput{
		EventCode:        code,
		Name:             "Show",
		Venue:            "Hall",
		Category:         "concert",
		StartsAt:         starts,
		TicketPriceCents: priceCents,
		SeatsAvailable:   seats,
	})
	if err != nil {
		t.Fatalf("create event: %v", err)
	}
	return event
}

func TestRegisterHashesPasswordAndForcesUserRole(t *testing.T) {
	h := newHarness()
	user, err := h.svc.Register(context.Background(), "Ada", "ada@example.com", "password1")
	if err != nil {
		t.Fatal(err)
	}
	if user.Role != domain.RoleUser {
		t.Fatalf("role = %q, want user", user.Role)
	}
	stored, err := h.repo.GetByEmail(context.Background(), "ada@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Role != domain.RoleUser {
		t.Fatalf("stored role = %q, want user", stored.Role)
	}
	if stored.PasswordHash == "password1" || stored.PasswordHash == "" {
		t.Fatal("password was not hashed")
	}
	if bcrypt.CompareHashAndPassword([]byte(stored.PasswordHash), []byte("password1")) != nil {
		t.Fatal("hash does not match password")
	}
}

func TestRegisterDuplicateEmail(t *testing.T) {
	h := newHarness()
	h.mustUser(t, "ada@example.com")
	_, err := h.svc.Register(context.Background(), "Ada", "ada@example.com", "password1")
	if !errors.Is(err, domain.ErrDuplicateEmail) {
		t.Fatalf("err = %v, want duplicate email", err)
	}
}

func TestLoginSuccessAndWrongPassword(t *testing.T) {
	h := newHarness()
	created := h.mustUser(t, "ada@example.com")

	token, user, err := h.svc.Login(context.Background(), "ada@example.com", "password1")
	if err != nil {
		t.Fatal(err)
	}
	if token == "" {
		t.Fatal("expected token")
	}
	if user.ID != created.ID {
		t.Fatalf("user id = %s, want %s", user.ID, created.ID)
	}

	_, _, err = h.svc.Login(context.Background(), "ada@example.com", "wrong-password")
	if !errors.Is(err, service.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want invalid credentials", err)
	}
}

func TestTicketCountBelowOneDoesNotCallBook(t *testing.T) {
	h := newHarness()
	user := h.mustUser(t, "ada@example.com")
	event := h.mustEvent(t, "E1", 10, h.now.Add(24*time.Hour), 1500)

	_, err := h.svc.Book(context.Background(), user.ID, event.ID, 0)
	var validation service.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("err = %v, want validation error", err)
	}
	if h.repo.bookCalls != 0 {
		t.Fatalf("Book called %d times, want 0", h.repo.bookCalls)
	}
	stored, _ := fakeEvents{h.repo}.GetByID(context.Background(), event.ID)
	if stored.SeatsAvailable != 10 {
		t.Fatalf("seats = %d, want 10", stored.SeatsAvailable)
	}
}

func TestTicketCountAboveSeatsRejected(t *testing.T) {
	h := newHarness()
	user := h.mustUser(t, "ada@example.com")
	event := h.mustEvent(t, "E1", 2, h.now.Add(24*time.Hour), 1500)

	_, err := h.svc.Book(context.Background(), user.ID, event.ID, 3)
	if !errors.Is(err, domain.ErrNotEnoughSeats) {
		t.Fatalf("err = %v, want not enough seats", err)
	}
	stored, _ := fakeEvents{h.repo}.GetByID(context.Background(), event.ID)
	if stored.SeatsAvailable != 2 {
		t.Fatalf("seats = %d, want 2", stored.SeatsAvailable)
	}
}

func TestPastEventCannotBeBooked(t *testing.T) {
	h := newHarness()
	user := h.mustUser(t, "ada@example.com")
	event := h.mustEvent(t, "E1", 10, h.now.Add(-time.Hour), 1500)

	_, err := h.svc.Book(context.Background(), user.ID, event.ID, 1)
	if !errors.Is(err, domain.ErrEventStarted) {
		t.Fatalf("err = %v, want event started", err)
	}
	stored, _ := fakeEvents{h.repo}.GetByID(context.Background(), event.ID)
	if stored.SeatsAvailable != 10 {
		t.Fatalf("seats = %d, want 10", stored.SeatsAvailable)
	}
}

func TestSuccessfulBookStoresTotalAsPriceTimesTickets(t *testing.T) {
	h := newHarness()
	user := h.mustUser(t, "ada@example.com")
	event := h.mustEvent(t, "E1", 10, h.now.Add(24*time.Hour), 1500)

	booking, err := h.svc.Book(context.Background(), user.ID, event.ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if booking.TotalPriceCents != 4500 {
		t.Fatalf("total = %d, want 4500", booking.TotalPriceCents)
	}
	if booking.Status != domain.StatusConfirmed {
		t.Fatalf("status = %s, want confirmed", booking.Status)
	}
	stored, _ := fakeEvents{h.repo}.GetByID(context.Background(), event.ID)
	if stored.SeatsAvailable != 7 {
		t.Fatalf("seats = %d, want 7", stored.SeatsAvailable)
	}
}

func TestOnlyOwnerCanCancel(t *testing.T) {
	h := newHarness()
	owner := h.mustUser(t, "ada@example.com")
	other := h.mustUser(t, "bob@example.com")
	event := h.mustEvent(t, "E1", 10, h.now.Add(24*time.Hour), 1500)
	booking, err := h.svc.Book(context.Background(), owner.ID, event.ID, 2)
	if err != nil {
		t.Fatal(err)
	}

	_, err = h.svc.CancelBooking(context.Background(), other.ID, booking.ID)
	if !errors.Is(err, service.ErrNotOwner) {
		t.Fatalf("err = %v, want not owner", err)
	}
	stored, _ := fakeEvents{h.repo}.GetByID(context.Background(), event.ID)
	if stored.SeatsAvailable != 8 {
		t.Fatalf("seats = %d, want 8", stored.SeatsAvailable)
	}
}

func TestCannotCancelTwice(t *testing.T) {
	h := newHarness()
	user := h.mustUser(t, "ada@example.com")
	event := h.mustEvent(t, "E1", 10, h.now.Add(24*time.Hour), 1500)
	booking, err := h.svc.Book(context.Background(), user.ID, event.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.svc.CancelBooking(context.Background(), user.ID, booking.ID); err != nil {
		t.Fatal(err)
	}
	_, err = h.svc.CancelBooking(context.Background(), user.ID, booking.ID)
	if !errors.Is(err, domain.ErrAlreadyCancelled) {
		t.Fatalf("err = %v, want already cancelled", err)
	}
	stored, _ := fakeEvents{h.repo}.GetByID(context.Background(), event.ID)
	if stored.SeatsAvailable != 10 {
		t.Fatalf("seats = %d, want 10", stored.SeatsAvailable)
	}
}

func TestCannotCancelAfterEventStarted(t *testing.T) {
	h := newHarness()
	user := h.mustUser(t, "ada@example.com")
	event := h.mustEvent(t, "E1", 10, h.now.Add(time.Hour), 1500)
	booking, err := h.svc.Book(context.Background(), user.ID, event.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(2 * time.Hour)

	_, err = h.svc.CancelBooking(context.Background(), user.ID, booking.ID)
	if !errors.Is(err, domain.ErrEventStarted) {
		t.Fatalf("err = %v, want event started", err)
	}
	stored, _ := fakeEvents{h.repo}.GetByID(context.Background(), event.ID)
	if stored.SeatsAvailable != 8 {
		t.Fatalf("seats = %d, want 8", stored.SeatsAvailable)
	}
}

func TestCancelReturnsSeats(t *testing.T) {
	h := newHarness()
	user := h.mustUser(t, "ada@example.com")
	event := h.mustEvent(t, "E1", 10, h.now.Add(24*time.Hour), 1500)
	booking, err := h.svc.Book(context.Background(), user.ID, event.ID, 4)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := h.svc.CancelBooking(context.Background(), user.ID, booking.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != domain.StatusCancelled {
		t.Fatalf("status = %s, want cancelled", cancelled.Status)
	}
	stored, _ := fakeEvents{h.repo}.GetByID(context.Background(), event.ID)
	if stored.SeatsAvailable != 10 {
		t.Fatalf("seats = %d, want 10", stored.SeatsAvailable)
	}
}

func TestDuplicateEventCodeRejected(t *testing.T) {
	h := newHarness()
	h.mustEvent(t, "E1", 10, h.now.Add(24*time.Hour), 1500)
	_, err := h.svc.CreateEvent(context.Background(), service.EventInput{
		EventCode:        "E1",
		Name:             "Other",
		Venue:            "Hall",
		Category:         "concert",
		StartsAt:         h.now.Add(48 * time.Hour),
		TicketPriceCents: 2000,
		SeatsAvailable:   5,
	})
	if !errors.Is(err, domain.ErrDuplicateEventCode) {
		t.Fatalf("err = %v, want duplicate event code", err)
	}
}

func TestAddSeatsRejectsZero(t *testing.T) {
	h := newHarness()
	event := h.mustEvent(t, "E1", 10, h.now.Add(24*time.Hour), 1500)
	_, err := h.svc.AddSeats(context.Background(), event.ID, 0)
	var validation service.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("err = %v, want validation error", err)
	}
	stored, _ := fakeEvents{h.repo}.GetByID(context.Background(), event.ID)
	if stored.SeatsAvailable != 10 {
		t.Fatalf("seats = %d, want 10", stored.SeatsAvailable)
	}
}
