# Architecture

```mermaid
flowchart LR
  Browser["Browser\nHTML, CSS, JavaScript"]
  Nginx["Frontend container\nnginx"]
  API["Backend container\nGin"]
  Middleware["JWT middleware"]
  Handler["HTTP handlers"]
  Service["Service interfaces"]
  Repo["Repository interfaces"]
  DB["PostgreSQL\npgx"]

  Browser --> Nginx
  Nginx -->|"pages and static files"| Browser
  Nginx -->|"/api"| API
  API --> Middleware
  Middleware --> Handler
  Handler --> Service
  Service --> Repo
  Repo --> DB
```

The system is three containers started from one Docker Compose file: nginx for the frontend, a Go API for the backend, and PostgreSQL for persistence. GitHub Actions runs the backend tests, the frontend tests, and a Trivy scan of the repository. The pipeline does not deploy.

The browser loads plain HTML, CSS, and JavaScript from nginx. The same nginx process proxies `/api` to the Go service, so the browser talks to one origin. The API is a Gin application. A request passes through JWT middleware, then an HTTP handler, then a service, then a repository. Handlers do not open database connections. Services depend on repository interfaces, and the pgx implementations of those interfaces are the only code that talks to PostgreSQL.

Authentication is stateless. Register and login are public. Login sets a JWT in an HttpOnly cookie. The browser sends that cookie with later requests, and JavaScript cannot read it. The middleware checks the signature and expiry. Logout calls the API, which clears the cookie. The database does not store sessions, tokens, or per-device records, so a token stays valid until it expires. Authentication is in place before the event and booking routes, and those routes reject a request that has no valid token. Admin actions also require an admin role on the user record.

PostgreSQL holds users, events, and bookings. A user has a role of user or admin. An event has a unique event code, name, venue, category, date and time, ticket price, and seats available. A booking stores the user, the event, the ticket count, the total price at booking time, the booking time, and a status of confirmed or cancelled. Seat changes happen in the same database transaction as the booking or cancellation that causes them.
