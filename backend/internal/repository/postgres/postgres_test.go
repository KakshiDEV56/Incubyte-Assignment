package postgres

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"eventbooking/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func migrationFile() (string, bool) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", false
	}
	dir := filepath.Dir(file)
	for {
		candidate := filepath.Join(dir, "db", "migrations", "001_init.sql")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func setupStore(t *testing.T) *Store {
	t.Helper()
	databaseURL := os.Getenv("DATABASE_URL")
	path, found := migrationFile()
	if databaseURL == "" || !found {
		t.Skip("DATABASE_URL is empty or migration file is missing")
	}

	ctx := context.Background()
	store, err := Connect(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(store.Close)

	sqlBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}

	var exists bool
	if err := store.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'users'
		)
	`).Scan(&exists); err != nil {
		t.Fatalf("check schema: %v", err)
	}
	if !exists {
		conn, err := store.pool.Acquire(ctx)
		if err != nil {
			t.Fatalf("acquire: %v", err)
		}
		_, err = conn.Conn().PgConn().Exec(ctx, string(sqlBytes)).ReadAll()
		conn.Release()
		if err != nil {
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "42P07" {
				t.Fatalf("apply migration: %v", err)
			}
		}
	}

	if _, err := store.pool.Exec(ctx, `TRUNCATE users, events, bookings RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return store
}

func TestCreateUser(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()
	user := domain.User{
		ID:           uuid.New(),
		Name:         "Ada",
		Email:        "ada@example.com",
		PasswordHash: "hash",
		Role:         domain.RoleUser,
		CreatedAt:    time.Now().UTC(),
	}
	if err := store.Users().Create(ctx, user); err != nil {
		t.Fatal(err)
	}
	got, err := store.Users().GetByEmail(ctx, user.Email)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != user.ID || got.Name != user.Name || got.Role != domain.RoleUser {
		t.Fatalf("got %+v", got)
	}
}

func TestCreateEvent(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()
	event := domain.Event{
		ID:               uuid.New(),
		EventCode:        "EVT-1",
		Name:             "Show",
		Venue:            "Hall",
		Category:         "concert",
		StartsAt:         time.Now().UTC().Add(24 * time.Hour),
		TicketPriceCents: 4999,
		SeatsAvailable:   20,
		CreatedAt:        time.Now().UTC(),
	}
	if err := store.Events().Create(ctx, event); err != nil {
		t.Fatal(err)
	}
	got, err := store.Events().GetByID(ctx, event.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.EventCode != event.EventCode || got.SeatsAvailable != 20 || got.TicketPriceCents != 4999 {
		t.Fatalf("got %+v", got)
	}
}

func seedUserAndEvent(t *testing.T, store *Store, seats int) (domain.User, domain.Event) {
	t.Helper()
	ctx := context.Background()
	user := domain.User{
		ID:           uuid.New(),
		Name:         "Ada",
		Email:        "ada@example.com",
		PasswordHash: "hash",
		Role:         domain.RoleUser,
		CreatedAt:    time.Now().UTC(),
	}
	if err := store.Users().Create(ctx, user); err != nil {
		t.Fatal(err)
	}
	event := domain.Event{
		ID:               uuid.New(),
		EventCode:        "EVT-1",
		Name:             "Show",
		Venue:            "Hall",
		Category:         "concert",
		StartsAt:         time.Now().UTC().Add(24 * time.Hour),
		TicketPriceCents: 1500,
		SeatsAvailable:   seats,
		CreatedAt:        time.Now().UTC(),
	}
	if err := store.Events().Create(ctx, event); err != nil {
		t.Fatal(err)
	}
	return user, event
}

func TestBookDecrementsSeats(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()
	user, event := seedUserAndEvent(t, store, 10)

	booking, err := store.Bookings().Book(ctx, user.ID, event.ID, 3, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if booking.TotalPriceCents != 4500 || booking.Status != domain.StatusConfirmed {
		t.Fatalf("booking %+v", booking)
	}
	got, err := store.Events().GetByID(ctx, event.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SeatsAvailable != 7 {
		t.Fatalf("seats = %d, want 7", got.SeatsAvailable)
	}
}

func TestInvalidBookDoesNotChangeSeats(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()
	user, event := seedUserAndEvent(t, store, 2)

	_, err := store.Bookings().Book(ctx, user.ID, event.ID, 5, time.Now().UTC())
	if !errors.Is(err, domain.ErrNotEnoughSeats) {
		t.Fatalf("err = %v, want not enough seats", err)
	}
	got, err := store.Events().GetByID(ctx, event.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SeatsAvailable != 2 {
		t.Fatalf("seats = %d, want 2", got.SeatsAvailable)
	}
}

func TestCancelRestoresSeats(t *testing.T) {
	store := setupStore(t)
	ctx := context.Background()
	user, event := seedUserAndEvent(t, store, 10)

	booking, err := store.Bookings().Book(ctx, user.ID, event.ID, 4, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := store.Bookings().Cancel(ctx, booking.ID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.Status != domain.StatusCancelled {
		t.Fatalf("status = %s, want cancelled", cancelled.Status)
	}
	got, err := store.Events().GetByID(ctx, event.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SeatsAvailable != 10 {
		t.Fatalf("seats = %d, want 10", got.SeatsAvailable)
	}
}
