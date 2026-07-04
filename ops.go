package main

import (
	"net/http"
	"runtime"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Build information, overridden at build time via
// -ldflags "-X main.version=... -X main.commit=... -X main.date=...".
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// healthzHandler is a liveness probe: it always reports OK while the process runs.
func (ts *taskServer) healthzHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyzHandler is a readiness probe: it reports OK only when the store (e.g. the
// database) is reachable, so a load balancer stops routing traffic when it is not.
func (ts *taskServer) readyzHandler(w http.ResponseWriter, req *http.Request) {
	if err := ts.store.Ping(req.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "store not ready")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// versionHandler reports the build metadata baked in at compile time.
func versionHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"version": version,
		"commit":  commit,
		"date":    date,
		"go":      runtime.Version(),
	})
}

// metricsHandler serves Prometheus metrics.
func metricsHandler() http.Handler { return promhttp.Handler() }
