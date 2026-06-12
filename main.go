// Command go-rest-task-api is a small REST server for managing tasks.
// Routing uses the chi router (github.com/go-chi/chi/v5); the data layer and
// JSON handling rely only on the standard library.
package main

import (
	"encoding/json"
	"log"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/thefcan/go-rest-task-api/internal/taskstore"
)

// taskServer wraps the data store and exposes HTTP handlers over it.
type taskServer struct {
	store *taskstore.TaskStore
}

func NewTaskServer() *taskServer {
	return &taskServer{store: taskstore.New()}
}

func (ts *taskServer) createTaskHandler(w http.ResponseWriter, req *http.Request) {
	log.Printf("handling task create at %s\n", req.URL.Path)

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
	log.Printf("handling get all tasks at %s\n", req.URL.Path)
	renderJSON(w, ts.store.GetAllTasks())
}

func (ts *taskServer) getTaskHandler(w http.ResponseWriter, req *http.Request) {
	log.Printf("handling get task at %s\n", req.URL.Path)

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
	log.Printf("handling delete task at %s\n", req.URL.Path)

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
	log.Printf("handling delete all tasks at %s\n", req.URL.Path)
	ts.store.DeleteAllTasks()
}

func (ts *taskServer) tagHandler(w http.ResponseWriter, req *http.Request) {
	log.Printf("handling tasks by tag at %s\n", req.URL.Path)
	renderJSON(w, ts.store.GetTasksByTag(chi.URLParam(req, "tag")))
}

func (ts *taskServer) dueHandler(w http.ResponseWriter, req *http.Request) {
	log.Printf("handling tasks by due at %s\n", req.URL.Path)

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
	server := NewTaskServer()
	r := chi.NewRouter()

	// Task collection and single-task routes, grouped under /task.
	r.Route("/task", func(r chi.Router) {
		r.Post("/", server.createTaskHandler)
		r.Get("/", server.getAllTasksHandler)
		r.Delete("/", server.deleteAllTasksHandler)
		r.Get("/{id}", server.getTaskHandler)
		r.Delete("/{id}", server.deleteTaskHandler)
	})

	// Query routes.
	r.Get("/tag/{tag}", server.tagHandler)
	r.Get("/due/{year}/{month}/{day}", server.dueHandler)

	port := os.Getenv("SERVERPORT")
	if port == "" {
		port = "8080"
	}

	addr := "localhost:" + port
	log.Printf("server listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, r))
}
