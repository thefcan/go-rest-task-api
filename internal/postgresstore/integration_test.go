//go:build integration

// Package postgresstore integration tests run the store against a real
// PostgreSQL instance started with testcontainers. They are gated behind the
// "integration" build tag so the default `go test ./...` stays fast and does
// not require Docker:
//
//	go test -tags integration ./internal/postgresstore/
package postgresstore

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/thefcan/go-rest-task-api/internal/taskstore"
)

func newPostgresStore(t *testing.T) *PostgresStore {
	t.Helper()
	ctx := context.Background()

	container, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("taskapi"),
		postgres.WithUsername("taskapi"),
		postgres.WithPassword("taskapi"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second)),
	)
	if err != nil {
		t.Fatalf("start postgres container: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(ctx) })

	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("connection string: %v", err)
	}

	store, err := New(ctx, dsn)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(store.Close)
	return store
}

func TestPostgresStoreIntegration(t *testing.T) {
	ctx := context.Background()
	store := newPostgresStore(t)

	if err := store.Ping(ctx); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	due := time.Date(2026, time.July, 1, 9, 0, 0, 0, time.UTC)

	// Create.
	created, err := store.CreateTask(ctx, "integration", []string{"go", "db"}, due)
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if created.Id == 0 {
		t.Error("CreateTask: id not assigned")
	}
	if created.Status != taskstore.StatusTodo {
		t.Errorf("new task status = %q, want todo", created.Status)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Error("timestamps not set by the database")
	}

	// Get.
	got, err := store.GetTask(ctx, created.Id)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if got.Text != "integration" || len(got.Tags) != 2 {
		t.Errorf("GetTask = %+v, want text 'integration' with 2 tags", got)
	}

	// Partial update: status + text, tags preserved.
	done := taskstore.StatusDone
	newText := "integration done"
	updated, err := store.UpdateTask(ctx, created.Id, taskstore.TaskUpdate{Status: &done, Text: &newText})
	if err != nil {
		t.Fatalf("UpdateTask: %v", err)
	}
	if updated.Status != taskstore.StatusDone || updated.Text != "integration done" {
		t.Errorf("UpdateTask = %+v, want status done and new text", updated)
	}
	if len(updated.Tags) != 2 {
		t.Errorf("UpdateTask dropped tags: %v", updated.Tags)
	}
	if updated.UpdatedAt.Before(created.UpdatedAt) {
		t.Error("updated_at went backwards")
	}

	// Update missing id -> ErrNotFound.
	if _, err := store.UpdateTask(ctx, 999999, taskstore.TaskUpdate{}); !errors.Is(err, taskstore.ErrNotFound) {
		t.Errorf("UpdateTask(missing) = %v, want ErrNotFound", err)
	}

	// Add more tasks for pagination.
	for i := 0; i < 4; i++ {
		if _, err := store.CreateTask(ctx, fmt.Sprintf("bulk-%d", i), nil, due); err != nil {
			t.Fatalf("CreateTask bulk: %v", err)
		}
	}

	page, total, err := store.ListTasks(ctx, taskstore.ListParams{Limit: 2, Offset: 0})
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if total != 5 {
		t.Errorf("total = %d, want 5", total)
	}
	if len(page) != 2 {
		t.Errorf("page size = %d, want 2", len(page))
	}
	if len(page) == 2 && page[0].Id > page[1].Id {
		t.Error("page not ordered by id")
	}

	// Status filter.
	doneList, doneTotal, err := store.ListTasks(ctx, taskstore.ListParams{Status: &done})
	if err != nil {
		t.Fatalf("ListTasks(status): %v", err)
	}
	if doneTotal != 1 || len(doneList) != 1 {
		t.Errorf("status filter: total=%d len=%d, want 1/1", doneTotal, len(doneList))
	}

	// Tag and due-date queries.
	tagged, err := store.GetTasksByTag(ctx, "go")
	if err != nil || len(tagged) != 1 {
		t.Errorf("GetTasksByTag(go) = %d tasks (err %v), want 1", len(tagged), err)
	}
	byDue, err := store.GetTasksByDueDate(ctx, 2026, time.July, 1)
	if err != nil || len(byDue) != 5 {
		t.Errorf("GetTasksByDueDate = %d tasks (err %v), want 5", len(byDue), err)
	}

	// Delete + not found.
	if err := store.DeleteTask(ctx, created.Id); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}
	if _, err := store.GetTask(ctx, created.Id); !errors.Is(err, taskstore.ErrNotFound) {
		t.Errorf("GetTask after delete = %v, want ErrNotFound", err)
	}
	if err := store.DeleteTask(ctx, created.Id); !errors.Is(err, taskstore.ErrNotFound) {
		t.Errorf("DeleteTask(missing) = %v, want ErrNotFound", err)
	}

	// Delete all.
	if err := store.DeleteAllTasks(ctx); err != nil {
		t.Fatalf("DeleteAllTasks: %v", err)
	}
	if _, total, _ := store.ListTasks(ctx, taskstore.ListParams{}); total != 0 {
		t.Errorf("after DeleteAllTasks, total = %d, want 0", total)
	}
}
