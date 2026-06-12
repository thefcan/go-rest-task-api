# go-rest-task-api

A production-style **REST API for task management, written in Go** — following the
[REST Servers in Go](https://eli.thegreenplace.net/2021/rest-servers-in-go-part-1-standard-library/)
series, evolving from the standard library up to a fully featured service.

## Why this project (CV value)
- Backs the "Go" claim on my CV with a **real, runnable backend service**.
- Idiomatic Go: clean package layout, a concurrency-safe data layer
  (`sync.Mutex`), JSON (de)serialization, strict `Content-Type` handling, and
  HTTP routing with the **chi** router — lightweight, idiomatic and fully
  `net/http`-compatible.
- **Production middleware stack**: request ID, real IP, **panic recovery**,
  request timeout, and **structured JSON logging** via the standard `log/slog`
  (observability you can ship).
- **Tested**: table-driven unit tests plus a race-checked concurrency test.
- Real dependency management (`go.mod` / `go.sum`, `go get`).
- Foundation for the high-value next steps: JWT auth, OpenAPI.

## Architecture
```
go-rest-task-api/
├── main.go                          # server wiring: router, middleware stack, routes
├── middleware.go                    # structured (slog) request-logging middleware
└── internal/
    └── taskstore/
        ├── taskstore.go             # concurrency-safe in-memory store (data layer)
        └── taskstore_test.go        # unit + concurrency tests
```
Transport and data layers are kept separate on purpose — the same separation
used in larger production services.

## API
| Method | Path                        | Description               |
|--------|-----------------------------|---------------------------|
| POST   | `/task/`                    | Create a task (JSON body) |
| GET    | `/task/`                    | List all tasks            |
| DELETE | `/task/`                    | Delete all tasks          |
| GET    | `/task/{id}`                | Get one task by id        |
| DELETE | `/task/{id}`                | Delete one task by id     |
| GET    | `/tag/{tag}`                | List tasks with a tag     |
| GET    | `/due/{year}/{month}/{day}` | List tasks due on a date  |

## Run
```bash
go run .
# {"level":"INFO","msg":"server listening","addr":"localhost:8080"}
# override the port with SERVERPORT
```
Every request is logged as a structured JSON line (method, path, status, bytes,
duration, request ID, remote IP).

## Try it
```bash
# create a task
curl -s -X POST localhost:8080/task/ \
  -H 'Content-Type: application/json' \
  -d '{"text":"CV icin Go projesi bitir","tags":["kariyer","go"],"due":"2026-07-01T00:00:00Z"}'

curl -s localhost:8080/task/        # list all
curl -s localhost:8080/task/0       # get by id
curl -s localhost:8080/tag/go       # by tag
```

## Tests
```bash
go test ./...          # run the unit tests
go test -race ./...    # with the race detector
```
The data layer is covered by table-driven unit tests, including a concurrency
test that verifies the store stays race-free under 100 simultaneous writers.

## Roadmap — the 7 parts
- [x] **Part 1 — Standard library**: in-memory store + `net/http` routing
- [x] **Part 2 — Router (chi)**: dependency management + grouped routes
- [ ] Part 3 — Web framework (Gin) — *skipped: chi already covers routing well*
- [ ] Part 4 — OpenAPI & Swagger
- [x] **Part 5 — Middleware**: request ID, real IP, panic recovery, timeout, structured logging
- [ ] Part 6 — Authentication (JWT)
- [ ] Part 7 — GraphQL

**After the series (extra CV value):** persist to PostgreSQL, Dockerize, add a
GitHub Actions CI pipeline — turning this into a deployable, tested service.
