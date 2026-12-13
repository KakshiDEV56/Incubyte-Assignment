# Event Ticket Booking

A small event ticket booking app: a Go API, a plain HTML frontend, and PostgreSQL. The browser talks only to http://localhost:8080. That same address serves the pages and proxies `/api` to the API.

You need Docker with Docker Compose.

## Start

From the repository root:

```bash
cp .env.example .env
docker compose up --build
```

Wait until the frontend, backend, and Postgres containers are running, then open http://localhost:8080.

Stop the stack with:

```bash
docker compose down
```

`.env` is not committed. Compose reads it when it is present. If you skip the copy, Compose still uses the same defaults as `.env.example`.

The API container uses this database URL. The host name `postgres` is the Compose service, so it works only inside the stack:

```text
postgres://event:event@postgres:5432/eventbooking?sslmode=disable
```

Postgres is also published on your machine at `localhost:5432`, with user `event`, password `event`, and database `eventbooking`.

## Admin account

The register page does not create an admin. Public registration always creates a normal user.

The API creates the admin once, when the backend container starts, from these values in `.env`:

| Variable | Default | Meaning |
|---|---|---|
| `ADMIN_EMAIL` | `admin@example.com` | Admin login email |
| `ADMIN_PASSWORD` | `adminpass123` | Admin login password |
| `ADMIN_NAME` | `Admin` | Name shown in the nav |

To use those defaults, leave the three lines as they are in `.env`, start the stack, and log in.

To choose a different admin, edit those three lines **before the first start**, then run `docker compose up --build`. The password must be at least 8 characters. The API inserts that admin only when the email is not already in the database. A later restart does not change an existing account's role or password, and it does not turn a normal user into an admin.

### Log in as admin

1. Open http://localhost:8080/login.html.
2. Email: `admin@example.com`
3. Password: `adminpass123`
4. After login, the top bar shows the name **Admin**, **My bookings**, **Admin**, and **Log out**.

Open **Admin**, or go to http://localhost:8080/admin.html. A normal user who opens that page sees "This page is for admins" and cannot change events.

On the admin page you can:

- Create an event. Required fields are event code, name, venue, category, start time, ticket price, and seats. Category is one of concert, conference, sports, or theatre. The start time must be in the future if you want people to book it. Event codes are unique.
- Save edits to an upcoming event.
- Add seats to an upcoming event.
- Delete an event that has no bookings. If anyone has booked it, deletion is refused.

## See the whole app

Use the admin once, then a normal user, so both sides are visible.

1. Log in as admin and create an event with a future start time, a price, and at least one seat. Example: code `SHOW-1`, name `Night Show`, venue `Hall A`, category concert, price `49.99`, seats `10`.
2. Click **Log out**.
3. Open http://localhost:8080/register.html and create a normal user. The password must be at least 8 characters. Registration does not log you in.
4. Log in as that user at http://localhost:8080/login.html.
5. The home page lists upcoming events. Use the filter form to search by name, venue, category, date, or price. Each event has a ticket count and a **Book** button. The button is disabled when the event is sold out or has already started.
6. Book 2 tickets. The seat count drops by 2. The price stored on the booking is the ticket price at that moment times the number of tickets.
7. Open **My bookings** at http://localhost:8080/bookings.html. **Cancel** is shown only while the booking is confirmed and the event has not started. Cancelling returns those seats. A booking cannot be cancelled twice.
8. Log out, log in as admin again, and confirm the seat count on the admin page. You can add seats or edit the event from there.

Login stores a JWT in an HttpOnly cookie. The pages cannot read that token. **Log out** calls the API, which clears the cookie. Event and booking pages require that cookie. Opening them while logged out sends you to the login page.

## Tests

Backend service tests do not need a database. Database tests run when `DATABASE_URL` points at Postgres.

```bash
cd backend && go test ./...
cd frontend && npm test
```

With the Compose Postgres container running, the database tests use `localhost` rather than the `postgres` host name:

```bash
cd backend && DATABASE_URL=postgres://event:event@localhost:5432/eventbooking?sslmode=disable go test ./...
```

GitHub Actions runs both test suites. Nothing is deployed.

## My AI Usage

Cursor was used to implement this project from the Incubyte event booking assessment: the service layout, SQL schema, HTTP handlers, frontend pages, tests, and the CI workflow. The business rules were checked against the assessment and kept in the service and repository transaction instead of being left as generated guesses. Using Cursor made the three parts move at the same time, and the review pass was still required so the cookie, schema, and pages agreed.
