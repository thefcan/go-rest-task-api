package main

import (
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"

	"github.com/thefcan/go-rest-task-api/internal/auth"
)

// taskServer wraps the store, authenticator and user store, and exposes HTTP
// handlers and a router over them.
type taskServer struct {
	store  Store
	auth   *auth.Authenticator
	users  *users
	logger *slog.Logger
}

// NewTaskServer wires a task server over the given store and authenticator.
func NewTaskServer(store Store, authenticator *auth.Authenticator, logger *slog.Logger) *taskServer {
	return &taskServer{
		store:  store,
		auth:   authenticator,
		users:  newUsers(),
		logger: logger,
	}
}

// router builds the chi router with the full middleware stack and routes.
// Operational endpoints (health, readiness, version, metrics) are mounted
// outside the rate limiter so probes and Prometheus scrapes are never throttled.
func (ts *taskServer) router(gqlHandler http.Handler) http.Handler {
	r := chi.NewRouter()

	// Global middleware (outermost first).
	r.Use(middleware.RequestID)
	r.Use(requestLogger(ts.logger))
	r.Use(metricsMiddleware)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(15 * time.Second))

	// Operational endpoints — public, unthrottled.
	r.Get("/healthz", ts.healthzHandler)
	r.Get("/readyz", ts.readyzHandler)
	r.Get("/version", versionHandler)
	r.Handle("/metrics", metricsHandler())

	// Everything else is body-size limited and rate limited per client IP.
	r.Group(func(r chi.Router) {
		r.Use(maxBytes(1 << 20)) // 1 MiB request bodies
		r.Use(httprate.LimitBy(100, time.Minute, rateLimitKey))

		// Public: login + browsable API documentation.
		r.Post("/login", ts.loginHandler)
		r.Get("/openapi.yaml", openAPIHandler)
		r.Get("/docs", swaggerUIHandler)

		// Authenticated API.
		r.Group(func(r chi.Router) {
			r.Use(ts.authMiddleware)

			r.Route("/task", func(r chi.Router) {
				r.Post("/", ts.createTaskHandler)
				r.Get("/", ts.listTasksHandler)
				r.Delete("/", ts.deleteAllTasksHandler)
				r.Get("/{id}", ts.getTaskHandler)
				r.Patch("/{id}", ts.updateTaskHandler)
				r.Delete("/{id}", ts.deleteTaskHandler)
			})

			r.Get("/tag/{tag}", ts.tagHandler)
			r.Get("/due/{year}/{month}/{day}", ts.dueHandler)

			// GraphQL endpoint (queries + mutations) over the same Store.
			r.Handle("/graphql", gqlHandler)
		})
	})

	return r
}

// writeJSON marshals v and writes it with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	buf, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(buf)
}

// writeError writes a JSON error envelope: {"error": "..."}.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// rateLimitKey buckets the rate limiter by the direct peer IP. Behind a proxy
// or load balancer, resolve the real client IP first (e.g. with a chi
// ClientIPFrom* middleware) so clients are not all collapsed into one bucket.
func rateLimitKey(r *http.Request) (string, error) {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr, nil
	}
	return ip, nil
}
