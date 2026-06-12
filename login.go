package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// contextKey is an unexported context-key type, to avoid collisions with keys
// defined in other packages.
type contextKey string

const userContextKey contextKey = "username"

// users is a tiny in-memory credential store. In production this would be a
// database of users with bcrypt-hashed passwords; the comparison pattern below
// is identical.
type users struct {
	hashes    map[string][]byte
	dummyHash []byte
}

func newUsers() *users {
	// Demo account: admin / password123. The password is only ever stored as a
	// bcrypt hash, never in plaintext.
	hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)
	dummy, _ := bcrypt.GenerateFromPassword([]byte("dummy"), bcrypt.DefaultCost)
	return &users{
		hashes:    map[string][]byte{"admin": hash},
		dummyHash: dummy,
	}
}

// valid reports whether username/password match a stored bcrypt hash. It always
// performs one bcrypt comparison so response time does not reveal whether the
// username exists (mitigates username enumeration via timing).
func (u *users) valid(username, password string) bool {
	hash, ok := u.hashes[username]
	if !ok {
		hash = u.dummyHash
	}
	err := bcrypt.CompareHashAndPassword(hash, []byte(password))
	return ok && err == nil
}

// loginHandler authenticates credentials and returns a signed JWT.
func (ts *taskServer) loginHandler(w http.ResponseWriter, req *http.Request) {
	type loginRequest struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	type loginResponse struct {
		Token string `json:"token"`
	}

	var lr loginRequest
	dec := json.NewDecoder(req.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&lr); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if !ts.users.valid(lr.Username, lr.Password) {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	token, err := ts.auth.GenerateToken(lr.Username)
	if err != nil {
		http.Error(w, "could not issue token", http.StatusInternalServerError)
		return
	}
	renderJSON(w, loginResponse{Token: token})
}

// authMiddleware rejects requests without a valid Bearer token and stores the
// authenticated username in the request context for downstream handlers.
func (ts *taskServer) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		token, ok := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			http.Error(w, "missing or malformed Authorization header", http.StatusUnauthorized)
			return
		}
		username, err := ts.auth.Verify(token)
		if err != nil {
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(req.Context(), userContextKey, username)
		next.ServeHTTP(w, req.WithContext(ctx))
	})
}
