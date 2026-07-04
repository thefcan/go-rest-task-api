package taskstore

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestCreateAndGetTask(t *testing.T) {
	ctx := context.Background()
	ts := New()
	due := time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC)

	created, err := ts.CreateTask(ctx, "write tests", []string{"go", "tdd"}, due)
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if created.Status != StatusTodo {
		t.Errorf("new task Status = %q, want %q", created.Status, StatusTodo)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Error("new task should have CreatedAt and UpdatedAt set")
	}

	got, err := ts.GetTask(ctx, created.Id)
	if err != nil {
		t.Fatalf("GetTask(%d): %v", created.Id, err)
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
	if _, err := ts.GetTask(ctx, 42); !errors.Is(err, ErrNotFound) {
		t.Errorf("GetTask on empty store: got %v, want ErrNotFound", err)
	}
}

func TestUpdateTask(t *testing.T) {
	ctx := context.Background()
	ts := New()
	created, _ := ts.CreateTask(ctx, "original", []string{"go"}, time.Now())

	// Partial update: only status changes, text is preserved.
	done := StatusDone
	updated, err := ts.UpdateTask(ctx, created.Id, TaskUpdate{Status: &done})
	if err != nil {
		t.Fatalf("UpdateTask: %v", err)
	}
	if updated.Status != StatusDone {
		t.Errorf("Status = %q, want %q", updated.Status, StatusDone)
	}
	if updated.Text != "original" {
		t.Errorf("Text = %q, want it unchanged (%q)", updated.Text, "original")
	}
	if updated.UpdatedAt.Before(created.UpdatedAt) {
		t.Error("UpdatedAt should not go backwards after an update")
	}

	// Update text too.
	newText := "changed"
	updated, _ = ts.UpdateTask(ctx, created.Id, TaskUpdate{Text: &newText})
	if updated.Text != "changed" || updated.Status != StatusDone {
		t.Errorf("after text update: got text=%q status=%q, want text=changed status=done",
			updated.Text, updated.Status)
	}
}

func TestUpdateTaskNotFound(t *testing.T) {
	ctx := context.Background()
	ts := New()
	if _, err := ts.UpdateTask(ctx, 999, TaskUpdate{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("UpdateTask on missing id: got %v, want ErrNotFound", err)
	}
}

func TestDeleteTask(t *testing.T) {
	ctx := context.Background()
	ts := New()
	created, _ := ts.CreateTask(ctx, "temp", nil, time.Now())

	if err := ts.DeleteTask(ctx, created.Id); err != nil {
		t.Fatalf("DeleteTask(%d): %v", created.Id, err)
	}
	if _, err := ts.GetTask(ctx, created.Id); !errors.Is(err, ErrNotFound) {
		t.Error("task still present after delete")
	}
	if err := ts.DeleteTask(ctx, created.Id); !errors.Is(err, ErrNotFound) {
		t.Error("deleting a missing task: expected ErrNotFound")
	}
}

func TestListTasksPagination(t *testing.T) {
	ctx := context.Background()
	ts := New()
	for i := 0; i < 5; i++ {
		ts.CreateTask(ctx, "task", nil, time.Now())
	}

	page, total, err := ts.ListTasks(ctx, ListParams{Limit: 2, Offset: 0})
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if total != 5 {
		t.Errorf("total = %d, want 5", total)
	}
	if len(page) != 2 {
		t.Fatalf("page size = %d, want 2", len(page))
	}
	if page[0].Id > page[1].Id {
		t.Error("page should be ordered by id ascending")
	}

	// Offset past the last page returns an empty page but the true total.
	page, total, _ = ts.ListTasks(ctx, ListParams{Limit: 2, Offset: 10})
	if len(page) != 0 || total != 5 {
		t.Errorf("offset past end: len=%d total=%d, want 0 and 5", len(page), total)
	}
}

func TestListTasksStatusFilter(t *testing.T) {
	ctx := context.Background()
	ts := New()
	a, _ := ts.CreateTask(ctx, "a", nil, time.Now())
	ts.CreateTask(ctx, "b", nil, time.Now())
	done := StatusDone
	ts.UpdateTask(ctx, a.Id, TaskUpdate{Status: &done})

	page, total, _ := ts.ListTasks(ctx, ListParams{Status: &done})
	if total != 1 || len(page) != 1 || page[0].Id != a.Id {
		t.Errorf("status filter done: got total=%d len=%d, want 1 task (id %d)", total, len(page), a.Id)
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
	_, total, _ := ts.ListTasks(ctx, ListParams{})
	if total != 0 {
		t.Errorf("after DeleteAllTasks, total = %d, want 0", total)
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
	created, _ := ts.CreateTask(ctx, "isolated", tags, time.Now())

	tags[0] = "MUTATED"

	got, _ := ts.GetTask(ctx, created.Id)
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

	_, total, _ := ts.ListTasks(ctx, ListParams{})
	if total != n {
		t.Errorf("after %d concurrent creates, total = %d, want %d", n, total, n)
	}
}
