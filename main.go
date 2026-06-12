// Command go-rest-task-api is a small REST server for managing tasks.
// Routing uses the chi router (github.com/go-chi/chi/v5) with a production-style
// middleware stack (request ID, real IP, structured logging, panic recovery,
// timeout). Task routes are protected by JWT authentication; obtain a token from
// POST /login. The data layer and JSON handling rely only on the standard library.
package main

import (
	"encoding/json"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/thefcan/go-rest-task-api/internal/auth"
	"github.com/thefcan/go-rest-task-api/internal/taskstore"
)

// taskServer wraps the data store, authenticator and user store, and exposes
// HTTP handlers over them.
type taskServer struct {
	store *taskstore.TaskStore
	auth  *auth.Authenticator
	users *users
}

func NewTaskServer(authenticator *auth.Authenticator) *taskServer {
	return &taskServer{
		store: taskstore.New(),
		auth:  authenticator,
		users: newUsers(),
	}
}

func (ts *taskServer) createTaskHandler(w http.ResponseWriter, req *http.Request) {
	// Local types to (de)serialize this endpoint's request/response.
	type RequestTask struct {
		Text string    `json:"text"`
		Tags []string  `json:"tags"`
		Due  time.Time `json:"due"`
	}
	type ResponseId struct {
		Id int `json:"id"`
	}

	// Enforce a JSON Content-Type.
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

	id := ts.store.CreateTask(rt.Text, rt.Tags, rt.Due)
	renderJSON(w, ResponseId{Id: id})
}

func (ts *taskServer) getAllTasksHandler(w http.ResponseWriter, req *http.Request) {
	renderJSON(w, ts.store.GetAllTasks())
}

func (ts *taskServer) getTaskHandler(w http.ResponseWriter, req *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(req, "id"))
	if err != nil {
		http.Error(w, "invalid task id", http.StatusBadRequest)
		return
	}
	task, err := ts.store.GetTask(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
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
	if err := ts.store.DeleteTask(id); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
}

func (ts *taskServer) deleteAllTasksHandler(w http.ResponseWriter, req *http.Request) {
	ts.store.DeleteAllTasks()
}

func (ts *taskServer) tagHandler(w http.ResponseWriter, req *http.Request) {
	renderJSON(w, ts.store.GetTasksByTag(chi.URLParam(req, "tag")))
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

	renderJSON(w, ts.store.GetTasksByDueDate(year, time.Month(month), day))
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

	server := NewTaskServer(authenticator)
	r := chi.NewRouter()

	// Production-style middleware stack (outermost first).
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(requestLogger(logger))
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(15 * time.Second))

	// Public: exchange credentials for a JWT.
	r.Post("/login", server.loginHandler)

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
	})

	port := os.Getenv("SERVERPORT")
	if port == "" {
		port = "8080"
	}
	addr := "localhost:" + port

	logger.Info("server listening", "addr", addr)
	if err := http.ListenAndServe(addr, r); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
