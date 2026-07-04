// Package taskstore provides a concurrency-safe in-memory implementation of the
// task store, together with the shared domain types (Task, Status, TaskUpdate,
// ListParams) that every store implementation and the transport layers build on.
//
// The in-memory store is used when no database is configured. Its methods take a
// context.Context and return errors to satisfy the same interface as the
// database-backed store, even though the in-memory store never fails.
package taskstore

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// ErrNotFound is returned when a task with the requested id does not exist.
var ErrNotFound = errors.New("task not found")

// Pagination defaults applied by every store when a caller does not (or may not)
// specify a limit.
const (
	DefaultLimit = 20
	MaxLimit     = 100
)

// Status is the lifecycle state of a task.
type Status string

const (
	StatusTodo  Status = "todo"
	StatusDoing Status = "doing"
	StatusDone  Status = "done"
)

// Valid reports whether s is one of the known statuses.
func (s Status) Valid() bool {
	switch s {
	case StatusTodo, StatusDoing, StatusDone:
		return true
	default:
		return false
	}
}

// Task is a single to-do item.
type Task struct {
	Id        int       `json:"id"`
	Text      string    `json:"text"`
	Tags      []string  `json:"tags"`
	Due       time.Time `json:"due"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TaskUpdate carries the fields to change in a partial update. A nil pointer
// leaves the corresponding field unchanged.
type TaskUpdate struct {
	Text   *string
	Tags   *[]string
	Due    *time.Time
	Status *Status
}

// ListParams controls pagination and filtering of a task listing.
type ListParams struct {
	Limit  int     // <= 0 selects DefaultLimit; values above MaxLimit are capped
	Offset int     // rows to skip; negatives are treated as 0
	Status *Status // optional exact-match status filter
}

// Normalize returns the effective limit and offset after applying the store
// defaults and bounds, so every implementation paginates identically.
func (p ListParams) Normalize() (limit, offset int) {
	limit = p.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	offset = p.Offset
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// TaskStore is an in-memory database of tasks, safe for concurrent use.
type TaskStore struct {
	mu sync.Mutex

	tasks  map[int]Task
	nextId int
}

// New creates a new, empty TaskStore.
func New() *TaskStore {
	return &TaskStore{
		tasks:  make(map[int]Task),
		nextId: 1,
	}
}

// CreateTask stores a new task (status "todo", timestamps set to now) and
// returns it.
func (ts *TaskStore) CreateTask(_ context.Context, text string, tags []string, due time.Time) (Task, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	now := time.Now().UTC()
	task := Task{
		Id:        ts.nextId,
		Text:      text,
		Tags:      append([]string{}, tags...), // defensive, non-nil copy
		Due:       due,
		Status:    StatusTodo,
		CreatedAt: now,
		UpdatedAt: now,
	}
	ts.tasks[ts.nextId] = task
	ts.nextId++
	return task, nil
}

// GetTask retrieves a task by id, returning ErrNotFound if it does not exist.
func (ts *TaskStore) GetTask(_ context.Context, id int) (Task, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	t, ok := ts.tasks[id]
	if !ok {
		return Task{}, fmt.Errorf("task id=%d: %w", id, ErrNotFound)
	}
	return t, nil
}

// UpdateTask applies a partial update to the task with the given id and returns
// the updated task, or ErrNotFound if it does not exist.
func (ts *TaskStore) UpdateTask(_ context.Context, id int, upd TaskUpdate) (Task, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	t, ok := ts.tasks[id]
	if !ok {
		return Task{}, fmt.Errorf("task id=%d: %w", id, ErrNotFound)
	}
	if upd.Text != nil {
		t.Text = *upd.Text
	}
	if upd.Tags != nil {
		t.Tags = append([]string{}, (*upd.Tags)...)
	}
	if upd.Due != nil {
		t.Due = *upd.Due
	}
	if upd.Status != nil {
		t.Status = *upd.Status
	}
	t.UpdatedAt = time.Now().UTC()
	ts.tasks[id] = t
	return t, nil
}

// DeleteTask deletes the task with the given id, returning ErrNotFound if it
// does not exist.
func (ts *TaskStore) DeleteTask(_ context.Context, id int) error {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	if _, ok := ts.tasks[id]; !ok {
		return fmt.Errorf("task id=%d: %w", id, ErrNotFound)
	}
	delete(ts.tasks, id)
	return nil
}

// DeleteAllTasks removes every task from the store.
func (ts *TaskStore) DeleteAllTasks(_ context.Context) error {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	ts.tasks = make(map[int]Task)
	return nil
}

// ListTasks returns a paginated, id-ordered page of tasks (optionally filtered
// by status) together with the total number of tasks that match the filter.
func (ts *TaskStore) ListTasks(_ context.Context, p ListParams) ([]Task, int, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	filtered := make([]Task, 0, len(ts.tasks))
	for _, t := range ts.tasks {
		if p.Status != nil && t.Status != *p.Status {
			continue
		}
		filtered = append(filtered, t)
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].Id < filtered[j].Id })

	total := len(filtered)
	limit, offset := p.Normalize()
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	page := append([]Task{}, filtered[offset:end]...)
	return page, total, nil
}

// GetTasksByTag returns all tasks that carry the given tag, id-ordered.
func (ts *TaskStore) GetTasksByTag(_ context.Context, tag string) ([]Task, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	tasks := []Task{}
taskloop:
	for _, task := range ts.tasks {
		for _, taskTag := range task.Tags {
			if taskTag == tag {
				tasks = append(tasks, task)
				continue taskloop
			}
		}
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].Id < tasks[j].Id })
	return tasks, nil
}

// GetTasksByDueDate returns all tasks due on the given calendar date, id-ordered.
func (ts *TaskStore) GetTasksByDueDate(_ context.Context, year int, month time.Month, day int) ([]Task, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	tasks := []Task{}
	for _, task := range ts.tasks {
		y, m, d := task.Due.Date()
		if y == year && m == month && d == day {
			tasks = append(tasks, task)
		}
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].Id < tasks[j].Id })
	return tasks, nil
}

// Ping reports store health. The in-memory store is always healthy.
func (ts *TaskStore) Ping(_ context.Context) error { return nil }
