# Event Ticket Booking

A small event ticket booking app: a Go API, a plain HTML frontend, and PostgreSQL.

## Run

From the repository root, copy the env example and start the frontend, API, and PostgreSQL together:

```bash
cp .env.example .env
docker compose up --build
```

Open http://localhost:8080.

The default database URL stays:

```text
postgres://event:event@postgres:5432/eventbooking?sslmode=disable
```

The seeded admin is `admin@example.com` / `adminpass123`. Registration creates a normal user. Login stores a JWT in an HttpOnly cookie. Logout clears that cookie.

## Tests

Backend tests use PostgreSQL when `DATABASE_URL` is set. Without it, the database tests are skipped and the service tests still run.

```bash
cd backend && go test ./...
cd frontend && npm test
```

GitHub Actions runs both test suites. Nothing is deployed.

## My AI Usage

Cursor was used to implement this project from the Incubyte event booking assessment: the service layout, SQL schema, HTTP handlers, frontend pages, tests, and the CI workflow. The business rules were checked against the assessment and kept in the service and repository transaction instead of being left as generated guesses. Using Cursor made the three parts move at the same time, and the review pass was still required so the cookie, schema, and pages agreed.
