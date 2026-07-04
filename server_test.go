package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/thefcan/go-rest-task-api/internal/auth"
	"github.com/thefcan/go-rest-task-api/internal/taskstore"
)

// newTestServer spins up an httptest server backed by a fresh in-memory store,
// and returns the server plus a valid bearer token for the demo account. Each
// call builds its own router (and therefore its own rate limiter), keeping tests
// independent.
func newTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()

	store := taskstore.New()
	authr := auth.New("test-secret", time.Hour)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	srv := NewTaskServer(store, authr, logger)
	gql, err := srv.graphqlHandler()
	if err != nil {
		t.Fatalf("graphqlHandler: %v", err)
	}
	hs := httptest.NewServer(srv.router(gql))
	t.Cleanup(hs.Close)

	return hs, loginToken(t, hs.URL)
}

func loginToken(t *testing.T, base string) string {
	t.Helper()
	resp, body := doJSON(t, http.MethodPost, base+"/login", "",
		`{"username":"admin","password":"password123"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login: status %d, body %s", resp.StatusCode, body)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &out); err != nil || out.Token == "" {
		t.Fatalf("login: could not read token from %s", body)
	}
	return out.Token
}

// doJSON performs an HTTP request with an optional bearer token and JSON body,
// returning the response and the fully-read body.
func doJSON(t *testing.T, method, url, token, body string) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

func TestAuthRequired(t *testing.T) {
	srv, token := newTestServer(t)

	// No token -> 401.
	if resp, _ := doJSON(t, http.MethodGet, srv.URL+"/task/", "", ""); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no token: status %d, want 401", resp.StatusCode)
	}
	// Bad token -> 401.
	if resp, _ := doJSON(t, http.MethodGet, srv.URL+"/task/", "not-a-real-token", ""); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("bad token: status %d, want 401", resp.StatusCode)
	}
	// Valid token -> 200.
	if resp, _ := doJSON(t, http.MethodGet, srv.URL+"/task/", token, ""); resp.StatusCode != http.StatusOK {
		t.Errorf("valid token: status %d, want 200", resp.StatusCode)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	srv, _ := newTestServer(t)
	resp, _ := doJSON(t, http.MethodPost, srv.URL+"/login", "",
		`{"username":"admin","password":"wrong"}`)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("wrong password: status %d, want 401", resp.StatusCode)
	}
}

func TestCreateValidation(t *testing.T) {
	srv, token := newTestServer(t)

	// Empty text -> 400.
	if resp, _ := doJSON(t, http.MethodPost, srv.URL+"/task/", token,
		`{"text":"   ","due":"2026-07-01T00:00:00Z"}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("empty text: status %d, want 400", resp.StatusCode)
	}
	// Unknown field -> 400 (DisallowUnknownFields).
	if resp, _ := doJSON(t, http.MethodPost, srv.URL+"/task/", token,
		`{"text":"x","due":"2026-07-01T00:00:00Z","bogus":1}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("unknown field: status %d, want 400", resp.StatusCode)
	}
	// Wrong content type -> 415.
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/task/", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("wrong content type: status %d, want 415", resp.StatusCode)
	}
}

func TestTaskCRUDFlow(t *testing.T) {
	srv, token := newTestServer(t)

	// Create.
	resp, body := doJSON(t, http.MethodPost, srv.URL+"/task/", token,
		`{"text":"ship it","tags":["go"],"due":"2026-07-10T09:00:00Z"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: status %d, body %s", resp.StatusCode, body)
	}
	if loc := resp.Header.Get("Location"); loc == "" {
		t.Error("create: missing Location header")
	}
	var created taskstore.Task
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("create: bad body %s", body)
	}
	if created.Status != taskstore.StatusTodo {
		t.Errorf("create: status %q, want todo", created.Status)
	}
	if created.CreatedAt.IsZero() {
		t.Error("create: created_at not set")
	}

	// Get.
	resp, _ = doJSON(t, http.MethodGet, srv.URL+"/task/1", token, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("get: status %d", resp.StatusCode)
	}

	// Patch status -> done.
	resp, body = doJSON(t, http.MethodPatch, srv.URL+"/task/1", token, `{"status":"done"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch: status %d, body %s", resp.StatusCode, body)
	}
	var patched taskstore.Task
	json.Unmarshal(body, &patched)
	if patched.Status != taskstore.StatusDone {
		t.Errorf("patch: status %q, want done", patched.Status)
	}
	if patched.Text != "ship it" {
		t.Errorf("patch: text changed to %q, should be preserved", patched.Text)
	}

	// Delete -> 204.
	if resp, _ := doJSON(t, http.MethodDelete, srv.URL+"/task/1", token, ""); resp.StatusCode != http.StatusNoContent {
		t.Errorf("delete: status %d, want 204", resp.StatusCode)
	}
	// Get after delete -> 404.
	if resp, _ := doJSON(t, http.MethodGet, srv.URL+"/task/1", token, ""); resp.StatusCode != http.StatusNotFound {
		t.Errorf("get after delete: status %d, want 404", resp.StatusCode)
	}
}

func TestPatchInvalidStatusAndNotFound(t *testing.T) {
	srv, token := newTestServer(t)

	// Invalid status -> 400.
	if resp, _ := doJSON(t, http.MethodPatch, srv.URL+"/task/1", token, `{"status":"nope"}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("invalid status: status %d, want 400", resp.StatusCode)
	}
	// Missing task -> 404.
	if resp, _ := doJSON(t, http.MethodPatch, srv.URL+"/task/999", token, `{"text":"x"}`); resp.StatusCode != http.StatusNotFound {
		t.Errorf("patch missing: status %d, want 404", resp.StatusCode)
	}
}

func TestListPaginationAndFilter(t *testing.T) {
	srv, token := newTestServer(t)
	for _, txt := range []string{"a", "b", "c"} {
		doJSON(t, http.MethodPost, srv.URL+"/task/", token,
			`{"text":"`+txt+`","due":"2026-07-10T09:00:00Z"}`)
	}
	// Mark one done.
	doJSON(t, http.MethodPatch, srv.URL+"/task/2", token, `{"status":"done"}`)

	// Page of 2 of 3.
	_, body := doJSON(t, http.MethodGet, srv.URL+"/task/?limit=2&offset=0", token, "")
	var page listResponse
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatalf("list: bad body %s", body)
	}
	if page.Total != 3 || len(page.Tasks) != 2 || page.Limit != 2 {
		t.Errorf("page: total=%d len=%d limit=%d, want 3/2/2", page.Total, len(page.Tasks), page.Limit)
	}
	if page.Tasks[0].Id > page.Tasks[1].Id {
		t.Error("page not ordered by id")
	}

	// Status filter.
	_, body = doJSON(t, http.MethodGet, srv.URL+"/task/?status=done", token, "")
	var filtered listResponse
	json.Unmarshal(body, &filtered)
	if filtered.Total != 1 || len(filtered.Tasks) != 1 || filtered.Tasks[0].Id != 2 {
		t.Errorf("filter done: total=%d len=%d, want 1/1 (id 2)", filtered.Total, len(filtered.Tasks))
	}

	// Invalid status query -> 400.
	if resp, _ := doJSON(t, http.MethodGet, srv.URL+"/task/?status=bogus", token, ""); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("invalid status filter: status %d, want 400", resp.StatusCode)
	}
}

func TestOpsEndpoints(t *testing.T) {
	srv, _ := newTestServer(t)
	for _, path := range []string{"/healthz", "/readyz", "/version"} {
		if resp, _ := doJSON(t, http.MethodGet, srv.URL+path, "", ""); resp.StatusCode != http.StatusOK {
			t.Errorf("%s: status %d, want 200", path, resp.StatusCode)
		}
	}
	_, body := doJSON(t, http.MethodGet, srv.URL+"/metrics", "", "")
	if !bytes.Contains(body, []byte("http_requests_total")) {
		t.Error("/metrics did not expose http_requests_total")
	}
}

func TestGraphQL(t *testing.T) {
	srv, token := newTestServer(t)

	// Create via mutation.
	mutation := `{"query":"mutation { createTask(text:\"via graphql\", tags:[\"go\"], due:\"2026-07-01T00:00:00Z\") { id text status } }"}`
	resp, body := doJSON(t, http.MethodPost, srv.URL+"/graphql", token, mutation)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("graphql mutation: status %d, body %s", resp.StatusCode, body)
	}
	var created struct {
		Data struct {
			CreateTask struct {
				ID     int    `json:"id"`
				Text   string `json:"text"`
				Status string `json:"status"`
			} `json:"createTask"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatalf("graphql create: bad body %s", body)
	}
	if created.Data.CreateTask.Status != "todo" || created.Data.CreateTask.Text != "via graphql" {
		t.Errorf("graphql create: got %+v, want text 'via graphql' status 'todo'", created.Data.CreateTask)
	}

	// Query it back.
	_, body = doJSON(t, http.MethodPost, srv.URL+"/graphql", token,
		`{"query":"{ tasks { id text status } }"}`)
	var listed struct {
		Data struct {
			Tasks []struct {
				Text string `json:"text"`
			} `json:"tasks"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &listed); err != nil {
		t.Fatalf("graphql query: bad body %s", body)
	}
	if len(listed.Data.Tasks) != 1 || listed.Data.Tasks[0].Text != "via graphql" {
		t.Errorf("graphql query: got %+v, want the created task", listed.Data.Tasks)
	}
}
