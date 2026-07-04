// Command go-rest-task-api is a small, production-style REST + GraphQL server for
// managing tasks. Routing uses chi with a production middleware stack; task
// routes are protected by JWT auth (POST /login to obtain a token). Tasks are
// stored in PostgreSQL when DATABASE_URL is set, otherwise in an in-memory store.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/thefcan/go-rest-task-api/internal/auth"
	"github.com/thefcan/go-rest-task-api/internal/postgresstore"
	"github.com/thefcan/go-rest-task-api/internal/taskstore"
)

// newStore returns a Postgres-backed store when DATABASE_URL is set, otherwise
// an in-memory store. The returned cleanup releases any held resources.
func newStore(ctx context.Context, logger *slog.Logger) (Store, func(), error) {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		pg, err := postgresstore.New(ctx, dsn)
		if err != nil {
			return nil, nil, err
		}
		logger.Info("using postgres store")
		return pg, pg.Close, nil
	}
	logger.Info("using in-memory store")
	return taskstore.New(), func() {}, nil
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "dev-only-insecure-secret"
		logger.Warn("JWT_SECRET not set; using an insecure development secret")
	}
	authenticator := auth.New(secret, time.Hour)

	store, cleanup, err := newStore(context.Background(), logger)
	if err != nil {
		logger.Error("could not initialise store", "error", err)
		os.Exit(1)
	}
	defer cleanup()

	server := NewTaskServer(store, authenticator, logger)

	gqlHandler, err := server.graphqlHandler()
	if err != nil {
		logger.Error("could not build graphql schema", "error", err)
		os.Exit(1)
	}

	// PORT is the conventional variable on most PaaS (Render, Fly, Cloud Run);
	// SERVERPORT is kept as a fallback for local use.
	port := os.Getenv("PORT")
	if port == "" {
		port = os.Getenv("SERVERPORT")
	}
	if port == "" {
		port = "8080"
	}
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           server.router(gqlHandler),
		ReadHeaderTimeout: 5 * time.Second,
	}

	// Trap SIGINT/SIGTERM so we can drain in-flight requests before exiting.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("server listening", "addr", srv.Addr, "version", version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		logger.Error("server failed", "error", err)
		os.Exit(1)
	case <-ctx.Done():
		logger.Info("shutdown signal received; draining connections")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped cleanly")
}
