// Command go-rest-task-api is a small REST server for managing tasks.
// Routing uses chi with a production middleware stack; task routes are protected
// by JWT auth (POST /login to obtain a token). Tasks are stored in PostgreSQL
// when DATABASE_URL is set, otherwise in an in-memory store.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/thefcan/go-rest-task-api/internal/auth"
	"github.com/thefcan/go-rest-task-api/internal/postgresstore"
	"github.com/thefcan/go-rest-task-api/internal/taskstore"
)

// taskServer wraps the store, authenticator and user store, and exposes HTTP
// handlers over them.
type taskServer struct {
	store Store
	auth  *auth.Authenticator
	users *users
}

func NewTaskServer(store Store, authenticator *auth.Authenticator) *taskServer {
	return &taskServer{
		store: store,
		auth:  authenticator,
		users: newUsers(),
	}
}

// newStore returns a Postgres-backed store when DATABASE_URL is set, otherwise
// an in-memory store. The returned cleanup releases any held resources.
func newStore(ctx context.Context, logger *slog.Logger) (Store, func(), error) {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		pg, err := postgresstore.New(ctx, dsn)
		if err != nil {
			return nil, nil, err
		}
		logger.Info("using postgres store")
		return pg, pg.Close, nil
	}
	logger.Info("using in-memory store")
	return taskstore.New(), func() {}, nil
}

func (ts *taskServer) createTaskHandler(w http.ResponseWriter, req *http.Request) {
	type RequestTask struct {
		Text string    `json:"text"`
		Tags []string  `json:"tags"`
		Due  time.Time `json:"due"`
	}
	type ResponseId struct {
		Id int `json:"id"`
	}

	mediatype, _, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if mediatype != "application/json" {
		http.Error(w, "expect application/json Content-Type", http.StatusUnsupportedMediaType)
		return
	}

	dec := json.NewDecoder(req.Body)
	dec.DisallowUnknownFields()
	var rt RequestTask
	if err := dec.Decode(&rt); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	id, err := ts.store.CreateTask(req.Context(), rt.Text, rt.Tags, rt.Due)
	if err != nil {
		http.Error(w, "could not create task", http.StatusInternalServerError)
		return
	}
	renderJSON(w, ResponseId{Id: id})
}

func (ts *taskServer) getAllTasksHandler(w http.ResponseWriter, req *http.Request) {
	tasks, err := ts.store.GetAllTasks(req.Context())
	if err != nil {
		http.Error(w, "could not list tasks", http.StatusInternalServerError)
		return
	}
	renderJSON(w, tasks)
}

func (ts *taskServer) getTaskHandler(w http.ResponseWriter, req *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(req, "id"))
	if err != nil {
		http.Error(w, "invalid task id", http.StatusBadRequest)
		return
	}
	task, err := ts.store.GetTask(req.Context(), id)
	if errors.Is(err, taskstore.ErrNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not get task", http.StatusInternalServerError)
		return
	}
	renderJSON(w, task)
}

func (ts *taskServer) deleteTaskHandler(w http.ResponseWriter, req *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(req, "id"))
	if err != nil {
		http.Error(w, "invalid task id", http.StatusBadRequest)
		return
	}
	err = ts.store.DeleteTask(req.Context(), id)
	if errors.Is(err, taskstore.ErrNotFound) {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "could not delete task", http.StatusInternalServerError)
		return
	}
}

func (ts *taskServer) deleteAllTasksHandler(w http.ResponseWriter, req *http.Request) {
	if err := ts.store.DeleteAllTasks(req.Context()); err != nil {
		http.Error(w, "could not delete tasks", http.StatusInternalServerError)
		return
	}
}

func (ts *taskServer) tagHandler(w http.ResponseWriter, req *http.Request) {
	tasks, err := ts.store.GetTasksByTag(req.Context(), chi.URLParam(req, "tag"))
	if err != nil {
		http.Error(w, "could not query tasks", http.StatusInternalServerError)
		return
	}
	renderJSON(w, tasks)
}

func (ts *taskServer) dueHandler(w http.ResponseWriter, req *http.Request) {
	year, errY := strconv.Atoi(chi.URLParam(req, "year"))
	month, errM := strconv.Atoi(chi.URLParam(req, "month"))
	day, errD := strconv.Atoi(chi.URLParam(req, "day"))
	if errY != nil || errM != nil || errD != nil ||
		month < int(time.January) || month > int(time.December) {
		http.Error(w, "expect /due/<year>/<month>/<day> with valid values", http.StatusBadRequest)
		return
	}

	tasks, err := ts.store.GetTasksByDueDate(req.Context(), year, time.Month(month), day)
	if err != nil {
		http.Error(w, "could not query tasks", http.StatusInternalServerError)
		return
	}
	renderJSON(w, tasks)
}

// renderJSON marshals v to JSON and writes it to w.
func renderJSON(w http.ResponseWriter, v any) {
	js, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(js)
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "dev-only-insecure-secret"
		logger.Warn("JWT_SECRET not set; using an insecure development secret")
	}
	authenticator := auth.New(secret, time.Hour)

	store, cleanup, err := newStore(context.Background(), logger)
	if err != nil {
		logger.Error("could not initialise store", "error", err)
		os.Exit(1)
	}
	defer cleanup()

	server := NewTaskServer(store, authenticator)

	gqlHandler, err := server.graphqlHandler()
	if err != nil {
		logger.Error("could not build graphql schema", "error", err)
		os.Exit(1)
	}

	r := chi.NewRouter()

	// Production-style middleware stack (outermost first).
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(requestLogger(logger))
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(15 * time.Second))

	// Public: exchange credentials for a JWT.
	r.Post("/login", server.loginHandler)

	// Public: browsable API documentation (Swagger UI at /docs).
	r.Get("/openapi.yaml", openAPIHandler)
	r.Get("/docs", swaggerUIHandler)

	// Everything below requires a valid Bearer token.
	r.Group(func(r chi.Router) {
		r.Use(server.authMiddleware)

		r.Route("/task", func(r chi.Router) {
			r.Post("/", server.createTaskHandler)
			r.Get("/", server.getAllTasksHandler)
			r.Delete("/", server.deleteAllTasksHandler)
			r.Get("/{id}", server.getTaskHandler)
			r.Delete("/{id}", server.deleteTaskHandler)
		})

		r.Get("/tag/{tag}", server.tagHandler)
		r.Get("/due/{year}/{month}/{day}", server.dueHandler)

		// GraphQL endpoint (queries + mutations) over the same Store.
		r.Handle("/graphql", gqlHandler)
	})

	port := os.Getenv("SERVERPORT")
	if port == "" {
		port = "8080"
	}
	addr := ":" + port

	logger.Info("server listening", "addr", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
