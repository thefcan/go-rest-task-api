# go-rest-task-api

[![CI](https://github.com/thefcan/go-rest-task-api/actions/workflows/ci.yml/badge.svg)](https://github.com/thefcan/go-rest-task-api/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)

A production-style **task management API in Go**, exposing the same data over
**REST and GraphQL** with JWT authentication, a pluggable persistence layer
(in-memory or PostgreSQL), Prometheus metrics, health probes and an OpenAPI 3.0
contract with a browsable Swagger UI.

It runs with **zero dependencies** in its in-memory mode, so you can try the full
API — including the interactive docs — without a database.

<!-- After deploying, add the live URL here, e.g. Live demo: https://go-rest-task-api.onrender.com/docs -->
**Deploy your own in one click** (runs in in-memory mode on Render's free plan):

[![Deploy to Render](https://render.com/images/deploy-to-render-button.svg)](https://render.com/deploy?repo=https://github.com/thefcan/go-rest-task-api)

<p align="center">
  <img src="docs/swagger.png" width="820" alt="Swagger UI listing the REST endpoints: auth, task CRUD with PATCH, tag and due-date queries, and ops endpoints (healthz, readyz, version, metrics)."/>
  <br/>
  <em>The self-hosted Swagger UI at <code>/docs</code>, generated from the embedded OpenAPI 3.0 spec.</em>
</p>

## Highlights

- **Two transports, one source of truth** — REST and GraphQL both sit on a shared
  `Store` interface (dependency inversion), with **in-memory** and **PostgreSQL**
  (pgx) implementations selected at runtime.
- **Full task lifecycle** — CRUD with **partial updates** (`PATCH`), a
  `status` workflow (`todo → doing → done`), tagging, due-date queries, plus
  **pagination and filtering**.
- **Security** — **JWT** (HS256) with algorithm pinning, **bcrypt**-hashed
  passwords, per-IP **rate limiting** and request **body-size limits**.
- **Production middleware** — request IDs, panic recovery, timeouts and
  **structured JSON logging** (`log/slog`).
- **Operations-ready** — liveness/readiness probes, **Prometheus** metrics, a
  build-info endpoint and **graceful shutdown** on `SIGTERM`.
- **Documented** — OpenAPI 3.0 spec with an embedded **Swagger UI**.
- **Tested** — unit, race-checked concurrency, **HTTP handler** and **PostgreSQL
  integration** tests (testcontainers), all run in CI next to **golangci-lint**.
- **Containerised** — multi-stage build to a **distroless non-root** image +
  docker-compose, and a one-click Render blueprint.

## Architecture

```
go-rest-task-api/
├── main.go              # startup, config, store selection, graceful shutdown
├── server.go            # server wiring, router + middleware stack, JSON helpers
├── handlers.go          # task REST handlers (CRUD, pagination, filtering)
├── ops.go               # health, readiness, version and Prometheus metrics
├── middleware.go        # structured request logging, metrics, body-size limit
├── login.go             # login handler, JWT auth middleware, user store
├── graphql.go           # GraphQL schema + handler over the Store
├── docs.go              # embedded OpenAPI spec + Swagger UI
├── store.go             # Store interface (dependency inversion)
├── Dockerfile           # multi-stage build → distroless image
├── docker-compose.yml   # API + PostgreSQL
├── render.yaml          # one-click Render deployment (in-memory mode)
├── api/openapi.yaml     # OpenAPI 3.0 description (served at /openapi.yaml)
└── internal/
    ├── auth/            # HS256 JWT issue/verify (+ tests)
    ├── postgresstore/   # PostgreSQL implementation (+ testcontainers tests)
    └── taskstore/       # in-memory implementation + domain types (+ tests)
```

The REST handlers and the GraphQL resolvers depend only on the `Store`
interface, so persistence and transport are fully decoupled.

## Quick start

```bash
# REST + GraphQL + PostgreSQL, all wired together:
docker compose up --build
# API on http://localhost:8080, Swagger UI on http://localhost:8080/docs
```

Or run it locally without a database (in-memory store):

```bash
JWT_SECRET="a-strong-secret" go run .
```

## Try it

```bash
# 1. Log in (demo account: admin / password123) and capture the JWT.
TOKEN=$(curl -s -X POST localhost:8080/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"password123"}' | jq -r .token)

# 2. Create a task (returns 201 + a Location header).
curl -s -X POST localhost:8080/task/ -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"text":"ship the API","tags":["go","backend"],"due":"2026-07-10T09:00:00Z"}'

# 3. Move it along its lifecycle with a partial update.
curl -s -X PATCH localhost:8080/task/1 -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -d '{"status":"doing"}'

# 4. List with pagination and a status filter.
curl -s "localhost:8080/task/?limit=2&status=doing" -H "Authorization: Bearer $TOKEN"
```

<p align="center">
  <img src="docs/demo.png" width="760" alt="Terminal session showing login, task creation (status todo), a PATCH moving it to doing, and a paginated, status-filtered listing."/>
</p>

## REST API

| Method | Path                        | Auth   | Description                                   |
|--------|-----------------------------|--------|-----------------------------------------------|
| POST   | `/login`                    | public | Exchange credentials for a JWT                |
| POST   | `/task/`                    | Bearer | Create a task → `201` + `Location`            |
| GET    | `/task/`                    | Bearer | List tasks — `?limit=&offset=&status=`        |
| DELETE | `/task/`                    | Bearer | Delete all tasks                              |
| GET    | `/task/{id}`                | Bearer | Get one task by id                            |
| PATCH  | `/task/{id}`                | Bearer | Partial update (`text`, `tags`, `due`, `status`) |
| DELETE | `/task/{id}`                | Bearer | Delete one task by id                         |
| GET    | `/tag/{tag}`                | Bearer | List tasks carrying a tag                     |
| GET    | `/due/{year}/{month}/{day}` | Bearer | List tasks due on a date                      |
| POST   | `/graphql`                  | Bearer | GraphQL queries + mutations                   |
| GET    | `/docs`                     | public | Swagger UI                                    |
| GET    | `/healthz` · `/readyz` · `/version` | public | Liveness · readiness · build info     |
| GET    | `/metrics`                  | public | Prometheus metrics                            |

`GET /task/` returns a paginated envelope: `{ "tasks": [...], "total", "limit", "offset" }`.

## Authentication

Both APIs require a JWT. Log in to get one, then send it as a `Bearer` header.
Passwords are stored only as **bcrypt** hashes, and the verifier **pins the
signing algorithm to HS256** to prevent algorithm-substitution attacks.

## GraphQL

A JWT-protected GraphQL API is served at `/graphql` (with the GraphiQL
playground) over the **same `Store`** as REST:

```graphql
type Query {
  tasks(limit: Int, offset: Int, status: String): [Task]
  task(id: Int!): Task
  tasksByTag(tag: String!): [Task]
}

type Mutation {
  createTask(text: String!, tags: [String], due: String!): Task
  updateTask(id: Int!, text: String, tags: [String], due: String, status: String): Task
  deleteTask(id: Int!): Boolean
}
```

## Configuration

| Variable            | Default              | Description                                             |
|---------------------|----------------------|---------------------------------------------------------|
| `DATABASE_URL`      | *(unset)*            | PostgreSQL DSN; when unset, the in-memory store is used |
| `JWT_SECRET`        | *dev-only insecure*  | HMAC secret used to sign JWTs                           |
| `PORT` / `SERVERPORT` | `8080`             | Listen port (`PORT` wins — the PaaS convention)         |

## Observability

- `GET /healthz` — liveness (always `200` while the process runs)
- `GET /readyz` — readiness; pings the store and returns `503` when it is down
- `GET /version` — build metadata (version, commit, date, Go version), injected via `-ldflags`
- `GET /metrics` — Prometheus request counters and latency histograms, labelled by route

## Testing

```bash
go test ./...            # unit + HTTP handler tests
go test -race ./...      # with the race detector
golangci-lint run ./...  # static analysis

# integration tests start a real PostgreSQL via testcontainers (needs Docker):
go test -tags integration ./internal/postgresstore/
```

CI runs formatting, `go vet`, race tests, the build, golangci-lint and the
PostgreSQL integration suite on every push.

## Deployment

The multi-stage `Dockerfile` produces a small **distroless, non-root** image:

```bash
docker build -t go-rest-task-api .
docker run --rm -p 8080:8080 -e JWT_SECRET=change-me go-rest-task-api
```

`render.yaml` describes a one-click deployment to [Render](https://render.com)
in in-memory mode (no database, free plan) with `/healthz` as the health check.

## License

[MIT](LICENSE) © 2026 Furkan Karafil
