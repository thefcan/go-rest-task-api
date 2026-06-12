package taskstore

import (
	"sync"
	"testing"
	"time"
)

func TestCreateAndGetTask(t *testing.T) {
	ts := New()
	due := time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC)
	id := ts.CreateTask("write tests", []string{"go", "tdd"}, due)

	got, err := ts.GetTask(id)
	if err != nil {
		t.Fatalf("GetTask(%d) returned error: %v", id, err)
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
	ts := New()
	if _, err := ts.GetTask(42); err == nil {
		t.Error("GetTask on empty store: expected error, got nil")
	}
}

func TestDeleteTask(t *testing.T) {
	ts := New()
	id := ts.CreateTask("temp", nil, time.Now())

	if err := ts.DeleteTask(id); err != nil {
		t.Fatalf("DeleteTask(%d) returned error: %v", id, err)
	}
	if _, err := ts.GetTask(id); err == nil {
		t.Error("task still present after delete")
	}
	if err := ts.DeleteTask(id); err == nil {
		t.Error("deleting a missing task: expected error, got nil")
	}
}

func TestDeleteAllTasks(t *testing.T) {
	ts := New()
	ts.CreateTask("a", nil, time.Now())
	ts.CreateTask("b", nil, time.Now())

	if err := ts.DeleteAllTasks(); err != nil {
		t.Fatalf("DeleteAllTasks returned error: %v", err)
	}
	if n := len(ts.GetAllTasks()); n != 0 {
		t.Errorf("after DeleteAllTasks, len = %d, want 0", n)
	}
}

func TestGetTasksByTag(t *testing.T) {
	ts := New()
	ts.CreateTask("first", []string{"go", "backend"}, time.Now())
	ts.CreateTask("second", []string{"go"}, time.Now())
	ts.CreateTask("third", []string{"docs"}, time.Now())

	if n := len(ts.GetTasksByTag("go")); n != 2 {
		t.Errorf("GetTasksByTag(go) = %d tasks, want 2", n)
	}
	if n := len(ts.GetTasksByTag("missing")); n != 0 {
		t.Errorf("GetTasksByTag(missing) = %d tasks, want 0", n)
	}
}

func TestGetTasksByDueDate(t *testing.T) {
	ts := New()
	morning := time.Date(2026, time.July, 1, 9, 0, 0, 0, time.UTC)
	evening := time.Date(2026, time.July, 1, 22, 0, 0, 0, time.UTC)
	nextMonth := time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)
	ts.CreateTask("morning", nil, morning)
	ts.CreateTask("evening", nil, evening)
	ts.CreateTask("next month", nil, nextMonth)

	if n := len(ts.GetTasksByDueDate(2026, time.July, 1)); n != 2 {
		t.Errorf("GetTasksByDueDate(2026-07-01) = %d, want 2", n)
	}
}

// TestCreateTaskCopiesTags ensures the store does not retain a reference to the
// caller's slice, so later mutations by the caller cannot corrupt stored data.
func TestCreateTaskCopiesTags(t *testing.T) {
	ts := New()
	tags := []string{"go", "backend"}
	id := ts.CreateTask("isolated", tags, time.Now())

	tags[0] = "MUTATED"

	got, _ := ts.GetTask(id)
	if got.Tags[0] != "go" {
		t.Errorf("stored tag mutated through caller's slice: got %q, want %q", got.Tags[0], "go")
	}
}

// TestConcurrentCreate exercises the mutex: 100 goroutines create tasks at once.
// Run with `go test -race` to verify there are no data races.
func TestConcurrentCreate(t *testing.T) {
	ts := New()
	const n = 100

	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			ts.CreateTask("concurrent", []string{"go"}, time.Now())
		}()
	}
	wg.Wait()

	if got := len(ts.GetAllTasks()); got != n {
		t.Errorf("after %d concurrent creates, len = %d, want %d", n, got, n)
	}
}
