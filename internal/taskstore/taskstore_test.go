package taskstore

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestCreateAndGetTask(t *testing.T) {
	ctx := context.Background()
	ts := New()
	due := time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC)

	id, err := ts.CreateTask(ctx, "write tests", []string{"go", "tdd"}, due)
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	got, err := ts.GetTask(ctx, id)
	if err != nil {
		t.Fatalf("GetTask(%d): %v", id, err)
	}
	if got.Text != "write tests" {
		t.Errorf("Text = %q, want %q", got.Text, "write tests")
	}
	if len(got.Tags) != 2 {
		t.Errorf("len(Tags) = %d, want 2", len(got.Tags))
	}
	if !got.Due.Equal(due) {
		t.Errorf("Due = %v, want %v", got.Due, due)
	}
}

func TestGetTaskNotFound(t *testing.T) {
	ctx := context.Background()
	ts := New()
	if _, err := ts.GetTask(ctx, 42); err == nil {
		t.Error("GetTask on empty store: expected error, got nil")
	}
}

func TestDeleteTask(t *testing.T) {
	ctx := context.Background()
	ts := New()
	id, _ := ts.CreateTask(ctx, "temp", nil, time.Now())

	if err := ts.DeleteTask(ctx, id); err != nil {
		t.Fatalf("DeleteTask(%d): %v", id, err)
	}
	if _, err := ts.GetTask(ctx, id); err == nil {
		t.Error("task still present after delete")
	}
	if err := ts.DeleteTask(ctx, id); err == nil {
		t.Error("deleting a missing task: expected error, got nil")
	}
}

func TestDeleteAllTasks(t *testing.T) {
	ctx := context.Background()
	ts := New()
	ts.CreateTask(ctx, "a", nil, time.Now())
	ts.CreateTask(ctx, "b", nil, time.Now())

	if err := ts.DeleteAllTasks(ctx); err != nil {
		t.Fatalf("DeleteAllTasks: %v", err)
	}
	tasks, _ := ts.GetAllTasks(ctx)
	if n := len(tasks); n != 0 {
		t.Errorf("after DeleteAllTasks, len = %d, want 0", n)
	}
}

func TestGetTasksByTag(t *testing.T) {
	ctx := context.Background()
	ts := New()
	ts.CreateTask(ctx, "first", []string{"go", "backend"}, time.Now())
	ts.CreateTask(ctx, "second", []string{"go"}, time.Now())
	ts.CreateTask(ctx, "third", []string{"docs"}, time.Now())

	goTasks, _ := ts.GetTasksByTag(ctx, "go")
	if n := len(goTasks); n != 2 {
		t.Errorf("GetTasksByTag(go) = %d tasks, want 2", n)
	}
	missing, _ := ts.GetTasksByTag(ctx, "missing")
	if n := len(missing); n != 0 {
		t.Errorf("GetTasksByTag(missing) = %d tasks, want 0", n)
	}
}

func TestGetTasksByDueDate(t *testing.T) {
	ctx := context.Background()
	ts := New()
	morning := time.Date(2026, time.July, 1, 9, 0, 0, 0, time.UTC)
	evening := time.Date(2026, time.July, 1, 22, 0, 0, 0, time.UTC)
	nextMonth := time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)
	ts.CreateTask(ctx, "morning", nil, morning)
	ts.CreateTask(ctx, "evening", nil, evening)
	ts.CreateTask(ctx, "next month", nil, nextMonth)

	due, _ := ts.GetTasksByDueDate(ctx, 2026, time.July, 1)
	if n := len(due); n != 2 {
		t.Errorf("GetTasksByDueDate(2026-07-01) = %d, want 2", n)
	}
}

// TestCreateTaskCopiesTags ensures the store does not retain a reference to the
// caller's slice, so later mutations by the caller cannot corrupt stored data.
func TestCreateTaskCopiesTags(t *testing.T) {
	ctx := context.Background()
	ts := New()
	tags := []string{"go", "backend"}
	id, _ := ts.CreateTask(ctx, "isolated", tags, time.Now())

	tags[0] = "MUTATED"

	got, _ := ts.GetTask(ctx, id)
	if got.Tags[0] != "go" {
		t.Errorf("stored tag mutated through caller's slice: got %q, want %q", got.Tags[0], "go")
	}
}

// TestConcurrentCreate exercises the mutex: 100 goroutines create tasks at once.
// Run with `go test -race` to verify there are no data races.
func TestConcurrentCreate(t *testing.T) {
	ctx := context.Background()
	ts := New()
	const n = 100

	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			ts.CreateTask(ctx, "concurrent", []string{"go"}, time.Now())
		}()
	}
	wg.Wait()

	tasks, _ := ts.GetAllTasks(ctx)
	if got := len(tasks); got != n {
		t.Errorf("after %d concurrent creates, len = %d, want %d", n, got, n)
	}
}
