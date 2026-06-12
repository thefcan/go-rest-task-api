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
- Real dependency management (`go.mod` / `go.sum`, `go get`).
- Foundation for the high-value next steps: middleware, JWT auth, OpenAPI.

## Architecture
```
go-rest-task-api/
├── main.go                    # HTTP server: chi routing + handlers (transport layer)
└── internal/
    └── taskstore/
        └── taskstore.go       # concurrency-safe in-memory store (data layer)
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
# server listening on localhost:8080   (override with SERVERPORT)
```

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

## Roadmap — the 7 parts
- [x] **Part 1 — Standard library**: in-memory store + `net/http` routing
- [x] **Part 2 — Router (chi)**: dependency management + grouped routes
- [ ] Part 3 — Web framework (Gin)
- [ ] Part 4 — OpenAPI & Swagger
- [ ] Part 5 — Middleware (logging, panic recovery)
- [ ] Part 6 — Authentication (JWT)
- [ ] Part 7 — GraphQL

**After the series (extra CV value):** persist to PostgreSQL, Dockerize, add a
GitHub Actions CI pipeline — turning this into a deployable, tested service.
