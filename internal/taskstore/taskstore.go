// Package taskstore provides a concurrency-safe in-memory implementation of the
// task store. It is used when no database is configured. Methods take a
// context.Context and return errors to satisfy the same interface as the
// database-backed store, even though the in-memory store never fails.
package taskstore

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrNotFound is returned when a task with the requested id does not exist.
var ErrNotFound = errors.New("task not found")

// Task is a single to-do item.
type Task struct {
	Id   int       `json:"id"`
	Text string    `json:"text"`
	Tags []string  `json:"tags"`
	Due  time.Time `json:"due"`
}

// TaskStore is an in-memory database of tasks, safe for concurrent use.
type TaskStore struct {
	sync.Mutex

	tasks  map[int]Task
	nextId int
}

// New creates a new, empty TaskStore.
func New() *TaskStore {
	return &TaskStore{
		tasks:  make(map[int]Task),
		nextId: 0,
	}
}

// CreateTask creates a new task in the store and returns its id.
func (ts *TaskStore) CreateTask(_ context.Context, text string, tags []string, due time.Time) (int, error) {
	ts.Lock()
	defer ts.Unlock()

	task := Task{
		Id:   ts.nextId,
		Text: text,
		Due:  due,
	}
	// Defensive copy so the caller can't mutate our stored slice.
	task.Tags = make([]string, len(tags))
	copy(task.Tags, tags)

	ts.tasks[ts.nextId] = task
	ts.nextId++
	return task.Id, nil
}

// GetTask retrieves a task by id, returning ErrNotFound if it does not exist.
func (ts *TaskStore) GetTask(_ context.Context, id int) (Task, error) {
	ts.Lock()
	defer ts.Unlock()

	t, ok := ts.tasks[id]
	if !ok {
		return Task{}, fmt.Errorf("task id=%d: %w", id, ErrNotFound)
	}
	return t, nil
}

// DeleteTask deletes the task with the given id, returning ErrNotFound if it
// does not exist.
func (ts *TaskStore) DeleteTask(_ context.Context, id int) error {
	ts.Lock()
	defer ts.Unlock()

	if _, ok := ts.tasks[id]; !ok {
		return fmt.Errorf("task id=%d: %w", id, ErrNotFound)
	}
	delete(ts.tasks, id)
	return nil
}

// DeleteAllTasks removes every task from the store.
func (ts *TaskStore) DeleteAllTasks(_ context.Context) error {
	ts.Lock()
	defer ts.Unlock()

	ts.tasks = make(map[int]Task)
	return nil
}

// GetAllTasks returns all tasks in the store, in arbitrary order.
func (ts *TaskStore) GetAllTasks(_ context.Context) ([]Task, error) {
	ts.Lock()
	defer ts.Unlock()

	allTasks := make([]Task, 0, len(ts.tasks))
	for _, task := range ts.tasks {
		allTasks = append(allTasks, task)
	}
	return allTasks, nil
}

// GetTasksByTag returns all tasks that carry the given tag, in arbitrary order.
func (ts *TaskStore) GetTasksByTag(_ context.Context, tag string) ([]Task, error) {
	ts.Lock()
	defer ts.Unlock()

	var tasks []Task

taskloop:
	for _, task := range ts.tasks {
		for _, taskTag := range task.Tags {
			if taskTag == tag {
				tasks = append(tasks, task)
				continue taskloop
			}
		}
	}
	return tasks, nil
}

// GetTasksByDueDate returns all tasks due on the given calendar date.
func (ts *TaskStore) GetTasksByDueDate(_ context.Context, year int, month time.Month, day int) ([]Task, error) {
	ts.Lock()
	defer ts.Unlock()

	var tasks []Task
	for _, task := range ts.tasks {
		y, m, d := task.Due.Date()
		if y == year && m == month && d == day {
			tasks = append(tasks, task)
		}
	}
	return tasks, nil
}
