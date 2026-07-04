package main

import (
	"context"
	"time"

	"github.com/thefcan/go-rest-task-api/internal/taskstore"
)

// Store is the persistence interface the server depends on. Both the in-memory
// taskstore and the Postgres store implement it, so the HTTP and GraphQL layers
// are agnostic to where tasks actually live (dependency inversion).
type Store interface {
	CreateTask(ctx context.Context, text string, tags []string, due time.Time) (taskstore.Task, error)
	GetTask(ctx context.Context, id int) (taskstore.Task, error)
	UpdateTask(ctx context.Context, id int, upd taskstore.TaskUpdate) (taskstore.Task, error)
	DeleteTask(ctx context.Context, id int) error
	DeleteAllTasks(ctx context.Context) error
	ListTasks(ctx context.Context, p taskstore.ListParams) ([]taskstore.Task, int, error)
	GetTasksByTag(ctx context.Context, tag string) ([]taskstore.Task, error)
	GetTasksByDueDate(ctx context.Context, year int, month time.Month, day int) ([]taskstore.Task, error)

	// Ping reports whether the underlying storage is reachable; it backs /readyz.
	Ping(ctx context.Context) error
}
