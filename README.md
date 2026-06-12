# go-rest-task-api

![CI](https://github.com/thefcan/go-rest-task-api/actions/workflows/ci.yml/badge.svg)

A production-style **REST API for task management, written in Go** — starting from
the [REST Servers in Go](https://eli.thegreenplace.net/2021/rest-servers-in-go-part-1-standard-library/)
series and hardened into a secured, database-backed, containerised service.

## Why this project (CV value)
- Backs the "Go" claim on my CV with a **real, runnable backend service**.
- Clean architecture: a **`Store` interface** (dependency inversion) with two
  implementations — in-memory and **PostgreSQL** (pgx) — selected at runtime.
- **JWT authentication** (HS256) with **bcrypt**-hashed passwords and
  algorithm-pinning to resist algorithm-substitution attacks.
- **Production middleware stack**: request ID, real IP, panic recovery,
  request timeout, and **structured JSON logging** via `log/slog`.
- **Containerised**: multi-stage Docker build on a distroless base (~20 MB) and a
  docker-compose stack with PostgreSQL.
- **CI**: GitHub Actions runs gofmt, vet, race tests and build on every push.
- **Tested**: table-driven unit tests, JWT security tests, and a race-checked
  concurrency test.

## Architecture
```
go-rest-task-api/
├── main.go                          # server wiring, store selection, handlers
├── store.go                         # Store interface (dependency inversion)
├── middleware.go                    # structured (slog) request-logging middleware
├── login.go                         # login handler, JWT auth middleware, user store
├── docs.go                          # embedded OpenAPI spec + Swagger UI
├── Dockerfile                       # multi-stage build -> distroless image
├── docker-compose.yml               # API + PostgreSQL
└── internal/
    ├── auth/                        # HS256 JWT issue/verify (+ tests)
    ├── postgresstore/               # PostgreSQL implementation (pgx)
    └── taskstore/                   # in-memory implementation (+ tests)
```
The HTTP layer depends only on the `Store` interface, so swapping persistence
backends needs no handler changes.

## API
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

## Run with Docker (recommended)
The whole stack (API + PostgreSQL) starts with one command:
```bash
docker compose up --build
# API on http://localhost:8080, PostgreSQL in a sibling container
```
The image is a multi-stage build on a distroless base (~20 MB, no shell, runs as
a non-root user).

## Run locally (without Docker)
```bash
# in-memory (no database needed)
JWT_SECRET="a-strong-secret" go run .

# with a local PostgreSQL
DATABASE_URL="postgres://user@localhost:5432/taskapi" \
JWT_SECRET="a-strong-secret" go run .
# SERVERPORT overrides the port (default 8080)
```
The server uses PostgreSQL when `DATABASE_URL` is set, otherwise an in-memory
store (handy for tests and quick local runs).

## API documentation
An OpenAPI 3.0 spec is served at `/openapi.yaml`, with a browsable **Swagger UI**
at `/docs` — both public. Open http://localhost:8080/docs in a browser.

## Authentication
Task routes require a JWT. Log in to get one, then send it as a `Bearer` header.
```bash
# 1. log in (demo account: admin / password123)
TOKEN=$(curl -s -X POST localhost:8080/login \
  -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"password123"}' | sed -E 's/.*"token":"([^"]+)".*/\1/')

# 2. create a task
curl -s -X POST localhost:8080/task/ -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"text":"finish the Go project","tags":["go"],"due":"2026-07-01T00:00:00Z"}'

# 3. list tasks
curl -s localhost:8080/task/ -H "Authorization: Bearer $TOKEN"
```
Passwords are stored only as **bcrypt** hashes; the verifier pins the signing
algorithm to **HS256** to prevent algorithm-substitution attacks.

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
- [x] **Part 4 — OpenAPI & Swagger**: hand-written OpenAPI 3.0 spec + embedded Swagger UI at /docs
- [x] **Part 5 — Middleware**: request ID, real IP, panic recovery, timeout, structured logging
- [x] **Part 6 — Authentication (JWT)**: bcrypt login, HS256 tokens, protected routes
- [ ] Part 7 — GraphQL

## Beyond the tutorial (production hardening)
- [x] **PostgreSQL persistence** behind a `Store` interface (pgx); in-memory fallback
- [x] **Docker** (multi-stage distroless image + docker-compose with Postgres)
- [x] **GitHub Actions CI** (gofmt, vet, race tests, build on every push)
