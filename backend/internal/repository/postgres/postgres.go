package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"eventbooking/internal/domain"
	"eventbooking/internal/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

type UserStore struct{ store *Store }
type EventStore struct{ store *Store }
type BookingStore struct{ store *Store }

var (
	_ repository.UserRepository    = (*UserStore)(nil)
	_ repository.EventRepository   = (*EventStore)(nil)
	_ repository.BookingRepository = (*BookingStore)(nil)
)

func Connect(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) Users() *UserStore       { return &UserStore{store: s} }
func (s *Store) Events() *EventStore     { return &EventStore{store: s} }
func (s *Store) Bookings() *BookingStore { return &BookingStore{store: s} }

func (s *UserStore) Create(ctx context.Context, user domain.User) error {
	_, err := s.store.pool.Exec(ctx, `
		INSERT INTO users (id, name, email, password_hash, role, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, user.ID, user.Name, user.Email, user.PasswordHash, user.Role, user.CreatedAt)
	if isUniqueViolation(err) {
		return domain.ErrDuplicateEmail
	}
	return err
}

func (s *UserStore) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	return scanUser(s.store.pool.QueryRow(ctx, `
		SELECT id, name, email, password_hash, role, created_at
		FROM users WHERE email = $1
	`, email))
}

func (s *UserStore) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return scanUser(s.store.pool.QueryRow(ctx, `
		SELECT id, name, email, password_hash, role, created_at
		FROM users WHERE id = $1
	`, id))
}

func scanUser(row pgx.Row) (domain.User, error) {
	var user domain.User
	err := row.Scan(&user.ID, &user.Name, &user.Email, &user.PasswordHash, &user.Role, &user.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, domain.ErrNotFound
	}
	return user, err
}

func (s *EventStore) Create(ctx context.Context, event domain.Event) error {
	_, err := s.store.pool.Exec(ctx, `
		INSERT INTO events (id, event_code, name, venue, category, starts_at, ticket_price_cents, seats_available, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, event.ID, event.EventCode, event.Name, event.Venue, event.Category, event.StartsAt, event.TicketPriceCents, event.SeatsAvailable, event.CreatedAt)
	if isUniqueViolation(err) {
		return domain.ErrDuplicateEventCode
	}
	return err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanEvent(row scanner) (domain.Event, error) {
	var event domain.Event
	err := row.Scan(
		&event.ID,
		&event.EventCode,
		&event.Name,
		&event.Venue,
		&event.Category,
		&event.StartsAt,
		&event.TicketPriceCents,
		&event.SeatsAvailable,
		&event.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Event{}, domain.ErrNotFound
	}
	return event, err
}

const eventColumns = `id, event_code, name, venue, category, starts_at, ticket_price_cents, seats_available, created_at`

func (s *EventStore) GetByID(ctx context.Context, id uuid.UUID) (domain.Event, error) {
	return scanEvent(s.store.pool.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE id = $1`, id))
}

func (s *EventStore) GetByCode(ctx context.Context, code string) (domain.Event, error) {
	return scanEvent(s.store.pool.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE event_code = $1`, code))
}

func (s *EventStore) ListUpcoming(ctx context.Context, now time.Time) ([]domain.Event, error) {
	rows, err := s.store.pool.Query(ctx, `SELECT `+eventColumns+` FROM events WHERE starts_at > $1 ORDER BY starts_at ASC`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectEvents(rows)
}

func (s *EventStore) Search(ctx context.Context, query domain.EventQuery, now time.Time) ([]domain.Event, error) {
	var b strings.Builder
	b.WriteString(`SELECT ` + eventColumns + ` FROM events WHERE 1=1`)
	args := make([]any, 0, 8)
	add := func(clause string, value any) {
		args = append(args, value)
		b.WriteString(fmt.Sprintf(clause, len(args)))
	}
	if query.Name != "" {
		add(` AND name ILIKE $%d ESCAPE '\'`, "%"+escapeLike(query.Name)+"%")
	}
	if query.Venue != "" {
		add(` AND venue ILIKE $%d ESCAPE '\'`, "%"+escapeLike(query.Venue)+"%")
	}
	if query.Category != "" {
		add(` AND category = $%d`, query.Category)
	}
	if query.From == nil && query.To == nil {
		add(` AND starts_at > $%d`, now)
	} else {
		if query.From != nil {
			add(` AND starts_at >= $%d`, *query.From)
		}
		if query.To != nil {
			add(` AND starts_at <= $%d`, *query.To)
		}
	}
	if query.MinPriceCents != nil {
		add(` AND ticket_price_cents >= $%d`, *query.MinPriceCents)
	}
	if query.MaxPriceCents != nil {
		add(` AND ticket_price_cents <= $%d`, *query.MaxPriceCents)
	}
	b.WriteString(` ORDER BY starts_at ASC`)

	rows, err := s.store.pool.Query(ctx, b.String(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectEvents(rows)
}

func collectEvents(rows pgx.Rows) ([]domain.Event, error) {
	events := make([]domain.Event, 0)
	for rows.Next() {
		event, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *EventStore) Update(ctx context.Context, event domain.Event) error {
	tag, err := s.store.pool.Exec(ctx, `
		UPDATE events
		SET event_code = $2, name = $3, venue = $4, category = $5, starts_at = $6,
		    ticket_price_cents = $7, seats_available = $8
		WHERE id = $1
	`, event.ID, event.EventCode, event.Name, event.Venue, event.Category, event.StartsAt, event.TicketPriceCents, event.SeatsAvailable)
	if isUniqueViolation(err) {
		return domain.ErrDuplicateEventCode
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *EventStore) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := s.store.pool.Exec(ctx, `DELETE FROM events WHERE id = $1`, id)
	if isForeignKeyViolation(err) {
		return domain.ErrEventHasBookings
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *EventStore) HasBookings(ctx context.Context, eventID uuid.UUID) (bool, error) {
	var exists bool
	err := s.store.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM bookings WHERE event_id = $1)`, eventID).Scan(&exists)
	return exists, err
}

func (s *EventStore) AddSeats(ctx context.Context, id uuid.UUID, seats int) (domain.Event, error) {
	tag, err := s.store.pool.Exec(ctx, `UPDATE events SET seats_available = seats_available + $1 WHERE id = $2`, seats, id)
	if err != nil {
		return domain.Event{}, err
	}
	if tag.RowsAffected() == 0 {
		return domain.Event{}, domain.ErrNotFound
	}
	return s.GetByID(ctx, id)
}

func (s *BookingStore) Book(ctx context.Context, userID uuid.UUID, eventID uuid.UUID, tickets int, now time.Time) (domain.Booking, error) {
	tx, err := s.store.pool.Begin(ctx)
	if err != nil {
		return domain.Booking{}, err
	}
	defer tx.Rollback(ctx)

	event, err := scanEvent(tx.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE id = $1 FOR UPDATE`, eventID))
	if err != nil {
		return domain.Booking{}, err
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
		BookedAt:        now.UTC(),
		Status:          domain.StatusConfirmed,
		StartsAt:        event.StartsAt,
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO bookings (id, user_id, event_id, tickets, total_price_cents, booked_at, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, booking.ID, booking.UserID, booking.EventID, booking.Tickets, booking.TotalPriceCents, booking.BookedAt, booking.Status)
	if err != nil {
		return domain.Booking{}, err
	}
	_, err = tx.Exec(ctx, `UPDATE events SET seats_available = seats_available - $1 WHERE id = $2`, tickets, eventID)
	if err != nil {
		return domain.Booking{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Booking{}, err
	}
	return booking, nil
}

func (s *BookingStore) GetByID(ctx context.Context, id uuid.UUID) (domain.Booking, error) {
	return scanBooking(s.store.pool.QueryRow(ctx, `
		SELECT b.id, b.user_id, b.event_id, e.name, b.tickets, b.total_price_cents, b.booked_at, b.status, e.starts_at
		FROM bookings b
		JOIN events e ON e.id = b.event_id
		WHERE b.id = $1
	`, id))
}

func (s *BookingStore) ListByUser(ctx context.Context, userID uuid.UUID) ([]domain.Booking, error) {
	rows, err := s.store.pool.Query(ctx, `
		SELECT b.id, b.user_id, b.event_id, e.name, b.tickets, b.total_price_cents, b.booked_at, b.status, e.starts_at
		FROM bookings b
		JOIN events e ON e.id = b.event_id
		WHERE b.user_id = $1
		ORDER BY b.booked_at DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bookings := make([]domain.Booking, 0)
	for rows.Next() {
		booking, err := scanBooking(rows)
		if err != nil {
			return nil, err
		}
		bookings = append(bookings, booking)
	}
	return bookings, rows.Err()
}

func scanBooking(row scanner) (domain.Booking, error) {
	var booking domain.Booking
	err := row.Scan(
		&booking.ID,
		&booking.UserID,
		&booking.EventID,
		&booking.EventName,
		&booking.Tickets,
		&booking.TotalPriceCents,
		&booking.BookedAt,
		&booking.Status,
		&booking.StartsAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Booking{}, domain.ErrNotFound
	}
	return booking, err
}

func (s *BookingStore) Cancel(ctx context.Context, id uuid.UUID, now time.Time) (domain.Booking, error) {
	tx, err := s.store.pool.Begin(ctx)
	if err != nil {
		return domain.Booking{}, err
	}
	defer tx.Rollback(ctx)

	var booking domain.Booking
	err = tx.QueryRow(ctx, `
		SELECT id, user_id, event_id, tickets, total_price_cents, booked_at, status
		FROM bookings WHERE id = $1 FOR UPDATE
	`, id).Scan(&booking.ID, &booking.UserID, &booking.EventID, &booking.Tickets, &booking.TotalPriceCents, &booking.BookedAt, &booking.Status)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Booking{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Booking{}, err
	}
	if booking.Status == domain.StatusCancelled {
		return domain.Booking{}, domain.ErrAlreadyCancelled
	}

	event, err := scanEvent(tx.QueryRow(ctx, `SELECT `+eventColumns+` FROM events WHERE id = $1 FOR UPDATE`, booking.EventID))
	if err != nil {
		return domain.Booking{}, err
	}
	if !event.StartsAt.After(now) {
		return domain.Booking{}, domain.ErrEventStarted
	}

	_, err = tx.Exec(ctx, `UPDATE bookings SET status = $2 WHERE id = $1`, id, domain.StatusCancelled)
	if err != nil {
		return domain.Booking{}, err
	}
	_, err = tx.Exec(ctx, `UPDATE events SET seats_available = seats_available + $1 WHERE id = $2`, booking.Tickets, booking.EventID)
	if err != nil {
		return domain.Booking{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Booking{}, err
	}

	booking.EventName = event.Name
	booking.StartsAt = event.StartsAt
	booking.Status = domain.StatusCancelled
	return booking, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func isForeignKeyViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	value = strings.ReplaceAll(value, `_`, `\_`)
	return value
}
