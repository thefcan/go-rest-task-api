# go-rest-task-api

![CI](https://github.com/thefcan/go-rest-task-api/actions/workflows/ci.yml/badge.svg)

A production-style **task management API written in Go** — starting from the
[REST Servers in Go](https://eli.thegreenplace.net/2021/rest-servers-in-go-part-1-standard-library/)
series and hardened into a secured, database-backed, containerised service that
exposes **both REST and GraphQL** over a shared data layer.

## Why this project (CV value)
- Backs the "Go" claim on my CV with a **real, runnable backend service**.
- Clean architecture: a **`Store` interface** (dependency inversion) with two
  implementations — in-memory and **PostgreSQL** (pgx) — selected at runtime.
- **Two APIs, one source of truth**: REST and **GraphQL** share the same `Store`.
- **JWT authentication** (HS256) with **bcrypt**-hashed passwords and
  algorithm-pinning to resist algorithm-substitution attacks.
- **Production middleware**: request ID, real IP, panic recovery, timeout, and
  **structured JSON logging** via `log/slog`.
- **Containerised** (multi-stage distroless image ~20 MB + docker-compose),
  **CI** (GitHub Actions), and **documented** (OpenAPI 3.0 + Swagger UI).
- **Tested**: unit tests, JWT security tests, and a race-checked concurrency test.

## Architecture
```
go-rest-task-api/
├── main.go                          # server wiring, store selection, handlers
├── store.go                         # Store interface (dependency inversion)
├── middleware.go                    # structured (slog) request-logging middleware
├── login.go                         # login handler, JWT auth middleware, user store
├── graphql.go                       # GraphQL schema + handler over the Store
├── docs.go                          # embedded OpenAPI spec + Swagger UI
├── Dockerfile                       # multi-stage build -> distroless image
├── docker-compose.yml               # API + PostgreSQL
└── internal/
    ├── auth/                        # HS256 JWT issue/verify (+ tests)
    ├── postgresstore/               # PostgreSQL implementation (pgx)
    └── taskstore/                   # in-memory implementation (+ tests)
```
The REST handlers and the GraphQL resolvers both depend only on the `Store`
interface, so persistence and transport are fully decoupled.

## REST API
| Method | Path                        | Auth   | Description               |
|--------|-----------------------------|--------|---------------------------|
| POST   | `/login`                    | public | Exchange credentials for a JWT |
| POST   | `/task/`                    | Bearer | Create a task (JSON body) |
| GET    | `/task/`                    | Bearer | List all tasks            |
| DELETE | `/task/`                    | Bearer | Delete all tasks          |
| GET    | `/task/{id}`                | Bearer | Get one task by id        |
| DELETE | `/task/{id}`                | Bearer | Delete one task by id     |
| GET    | `/tag/{tag}`                | Bearer | List tasks with a tag     |
| GET    | `/due/{year}/{month}/{day}` | Bearer | List tasks due on a date  |
| POST   | `/graphql`                  | Bearer | GraphQL queries + mutations |
| GET    | `/docs`                     | public | Swagger UI                |

## Run with Docker (recommended)
```bash
docker compose up --build
# API on http://localhost:8080, PostgreSQL in a sibling container
```

## Run locally (without Docker)
```bash
# in-memory (no database needed)
JWT_SECRET="a-strong-secret" go run .

# with a local PostgreSQL
DATABASE_URL="postgres://user@localhost:5432/taskapi" \
JWT_SECRET="a-strong-secret" go run .
```
The server uses PostgreSQL when `DATABASE_URL` is set, otherwise an in-memory store.

## Authentication
Both APIs require a JWT. Log in to get one, then send it as a `Bearer` header.
```bash
# demo account: admin / password123
TOKEN=$(curl -s -X POST localhost:8080/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"password123"}' | sed -E 's/.*"token":"([^"]+)".*/\1/')

curl -s localhost:8080/task/ -H "Authorization: Bearer $TOKEN"
```
Passwords are stored only as **bcrypt** hashes; the verifier pins the signing
algorithm to **HS256** to prevent algorithm-substitution attacks.

## GraphQL
A GraphQL API is served at `/graphql` (JWT-protected, GraphiQL playground
enabled) over the **same `Store`** as REST.
```bash
# mutation: create a task
curl -s -X POST localhost:8080/graphql -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"query":"mutation { createTask(text:\"via graphql\", tags:[\"go\"], due:\"2026-07-01T00:00:00Z\") { id text } }"}'

# query: list tasks
curl -s -X POST localhost:8080/graphql -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"query":"{ tasks { id text tags due } }"}'
```
Schema: `Query { tasks, task(id), tasksByTag(tag) }`,
`Mutation { createTask(text, tags, due), deleteTask(id) }`.

## API documentation
An OpenAPI 3.0 spec is served at `/openapi.yaml`, with a browsable **Swagger UI**
at `/docs` — both public. Open http://localhost:8080/docs in a browser.

## Tests
```bash
go test ./...          # unit + security tests
go test -race ./...    # with the race detector
```
The data layer has table-driven tests including a 100-goroutine concurrency
test; the auth layer has security tests (expiry, wrong secret, tampering).

## Roadmap — the 7 parts
- [x] **Part 1 — Standard library**: in-memory store + `net/http` routing
- [x] **Part 2 — Router (chi)**: dependency management + grouped routes
- [ ] Part 3 — Web framework (Gin) — *skipped: chi already covers routing well*
- [x] **Part 4 — OpenAPI & Swagger**: hand-written OpenAPI 3.0 spec + embedded Swagger UI
- [x] **Part 5 — Middleware**: request ID, real IP, panic recovery, timeout, structured logging
- [x] **Part 6 — Authentication (JWT)**: bcrypt login, HS256 tokens, protected routes
- [x] **Part 7 — GraphQL**: queries + mutations over the shared Store, JWT-protected

## Beyond the tutorial (production hardening)
- [x] **PostgreSQL persistence** behind a `Store` interface (pgx); in-memory fallback
- [x] **Docker** (multi-stage distroless image + docker-compose with Postgres)
- [x] **GitHub Actions CI** (gofmt, vet, race tests, build on every push)
