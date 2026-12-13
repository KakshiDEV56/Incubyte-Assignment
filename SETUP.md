# Setup

Run the frontend, the API, and PostgreSQL together from the repository root.

## Environment

```bash
cp .env.example .env
```

Keep the default database URL:

```text
postgres://event:event@postgres:5432/eventbooking?sslmode=disable
```

That URL is what the API uses inside Compose. The host name `postgres` is the database service. It matches `POSTGRES_USER`, `POSTGRES_PASSWORD`, and `POSTGRES_DB` in `.env.example`. `.env` is not committed.

## Start

```bash
docker compose up --build
```

Open http://localhost:8080.

The seeded admin is `admin@example.com` / `adminpass123`. Registration creates a normal user. Login sets an HttpOnly cookie. Logout clears that cookie.

Stop the stack with:

```bash
docker compose down
```

## Tests

Frontend:

```bash
cd frontend && npm test
```

Backend service tests do not need a database:

```bash
cd backend && go test ./...
```

Backend database tests use Postgres on the host port published by Compose. That URL uses `localhost` instead of `postgres`:

```bash
cd backend && DATABASE_URL=postgres://event:event@localhost:5432/eventbooking?sslmode=disable go test ./...
```
