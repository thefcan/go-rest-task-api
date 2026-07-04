package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/thefcan/go-rest-task-api/internal/taskstore"
)

// listResponse is the paginated envelope returned by GET /task/.
type listResponse struct {
	Tasks  []taskstore.Task `json:"tasks"`
	Total  int              `json:"total"`
	Limit  int              `json:"limit"`
	Offset int              `json:"offset"`
}

func (ts *taskServer) createTaskHandler(w http.ResponseWriter, req *http.Request) {
	if !hasJSONContentType(req) {
		writeError(w, http.StatusUnsupportedMediaType, "expect application/json Content-Type")
		return
	}
	var rt struct {
		Text string    `json:"text"`
		Tags []string  `json:"tags"`
		Due  time.Time `json:"due"`
	}
	if err := decodeJSON(req, &rt); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(rt.Text) == "" {
		writeError(w, http.StatusBadRequest, "text is required")
		return
	}

	task, err := ts.store.CreateTask(req.Context(), rt.Text, rt.Tags, rt.Due)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create task")
		return
	}
	w.Header().Set("Location", fmt.Sprintf("/task/%d", task.Id))
	writeJSON(w, http.StatusCreated, task)
}

func (ts *taskServer) listTasksHandler(w http.ResponseWriter, req *http.Request) {
	p, err := parseListParams(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tasks, total, err := ts.store.ListTasks(req.Context(), p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not list tasks")
		return
	}
	limit, offset := p.Normalize()
	writeJSON(w, http.StatusOK, listResponse{Tasks: tasks, Total: total, Limit: limit, Offset: offset})
}

func (ts *taskServer) getTaskHandler(w http.ResponseWriter, req *http.Request) {
	id, err := parseID(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid task id")
		return
	}
	task, err := ts.store.GetTask(req.Context(), id)
	if errors.Is(err, taskstore.ErrNotFound) {
		writeError(w, http.StatusNotFound, "task not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not get task")
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (ts *taskServer) updateTaskHandler(w http.ResponseWriter, req *http.Request) {
	id, err := parseID(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid task id")
		return
	}
	if !hasJSONContentType(req) {
		writeError(w, http.StatusUnsupportedMediaType, "expect application/json Content-Type")
		return
	}
	var body struct {
		Text   *string    `json:"text"`
		Tags   *[]string  `json:"tags"`
		Due    *time.Time `json:"due"`
		Status *string    `json:"status"`
	}
	if err := decodeJSON(req, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.Text != nil && strings.TrimSpace(*body.Text) == "" {
		writeError(w, http.StatusBadRequest, "text cannot be empty")
		return
	}

	upd := taskstore.TaskUpdate{Text: body.Text, Tags: body.Tags, Due: body.Due}
	if body.Status != nil {
		s := taskstore.Status(*body.Status)
		if !s.Valid() {
			writeError(w, http.StatusBadRequest, "invalid status (want todo, doing or done)")
			return
		}
		upd.Status = &s
	}

	task, err := ts.store.UpdateTask(req.Context(), id, upd)
	if errors.Is(err, taskstore.ErrNotFound) {
		writeError(w, http.StatusNotFound, "task not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update task")
		return
	}
	writeJSON(w, http.StatusOK, task)
}

func (ts *taskServer) deleteTaskHandler(w http.ResponseWriter, req *http.Request) {
	id, err := parseID(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid task id")
		return
	}
	err = ts.store.DeleteTask(req.Context(), id)
	if errors.Is(err, taskstore.ErrNotFound) {
		writeError(w, http.StatusNotFound, "task not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete task")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (ts *taskServer) deleteAllTasksHandler(w http.ResponseWriter, req *http.Request) {
	if err := ts.store.DeleteAllTasks(req.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not delete tasks")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (ts *taskServer) tagHandler(w http.ResponseWriter, req *http.Request) {
	tasks, err := ts.store.GetTasksByTag(req.Context(), chi.URLParam(req, "tag"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not query tasks")
		return
	}
	writeJSON(w, http.StatusOK, tasks)
}

func (ts *taskServer) dueHandler(w http.ResponseWriter, req *http.Request) {
	year, errY := strconv.Atoi(chi.URLParam(req, "year"))
	month, errM := strconv.Atoi(chi.URLParam(req, "month"))
	day, errD := strconv.Atoi(chi.URLParam(req, "day"))
	if errY != nil || errM != nil || errD != nil ||
		month < int(time.January) || month > int(time.December) {
		writeError(w, http.StatusBadRequest, "expect /due/<year>/<month>/<day> with valid values")
		return
	}

	tasks, err := ts.store.GetTasksByDueDate(req.Context(), year, time.Month(month), day)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not query tasks")
		return
	}
	writeJSON(w, http.StatusOK, tasks)
}

// parseListParams reads limit, offset and status from the query string.
func parseListParams(req *http.Request) (taskstore.ListParams, error) {
	q := req.URL.Query()
	var p taskstore.ListParams

	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return p, errors.New("invalid limit")
		}
		p.Limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return p, errors.New("invalid offset")
		}
		p.Offset = n
	}
	if v := q.Get("status"); v != "" {
		s := taskstore.Status(v)
		if !s.Valid() {
			return p, errors.New("invalid status (want todo, doing or done)")
		}
		p.Status = &s
	}
	return p, nil
}

// parseID reads the {id} path parameter as an int.
func parseID(req *http.Request) (int, error) {
	return strconv.Atoi(chi.URLParam(req, "id"))
}

// hasJSONContentType reports whether the request declares an application/json body.
func hasJSONContentType(req *http.Request) bool {
	mediatype, _, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
	return err == nil && mediatype == "application/json"
}

// decodeJSON strictly decodes the request body into v, rejecting unknown fields.
func decodeJSON(req *http.Request, v any) error {
	dec := json.NewDecoder(req.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
