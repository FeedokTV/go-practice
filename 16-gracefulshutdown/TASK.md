# 16 — Graceful shutdown done right

Roadmap item 2.6. Serves: postings 5/11 (Kubernetes);
self-assessment gaps: graceful shutdown (shaky), SIGTERM in Kubernetes (shaky).

## Task

In this folder, build a small HTTP service (`package main`) that shuts down cleanly on `SIGTERM` / `SIGINT`:

- A readiness endpoint (`GET /readyz`) and a slow work endpoint (e.g. `GET /slow`) that simulates in-flight work and queries a DB resource before responding.
- At least one background worker goroutine started by the service and drained on shutdown.
- Ordered shutdown triggered by `signal.NotifyContext`: flip readiness to failing, shut down the HTTP server with a bounded deadline shorter than the pod grace period, drain background workers, and close the DB resource last.
- A test (and/or script for real `SIGTERM`) proving that when termination arrives mid-request, the slow request still completes and the process exits `0` before the deadline.

## Constraints

- Standard library `net/http` and `os/signal` (`pgxpool` optional if you want to hit local Postgres; a small closeable DB struct whose queries fail after `Close()` is equally fine and keeps CI self-contained).
- If you use `TEST_DB_DSN`, tests must skip / exit 0 when it is unset so `go test ./...` at the repo root stays green.
- Platform note (Windows): Go's `os.Process.Signal(syscall.SIGTERM)` returns `not supported by windows`. Keep lifecycle logic in a testable `run(ctx, ...)` function for `go test -race` on Windows, and verify real `SIGTERM` + exit code `0` via WSL (`go run` / binary + `kill -TERM`), Docker (`docker stop`), or a `!windows` subprocess test.
- Nothing past "done enough": Kubernetes manifests and probe YAML belong to item 3.4.

## Done enough (acceptance)

- [ ] 1. `main` wires `signal.NotifyContext` for `SIGINT` and `SIGTERM` into the service lifecycle.
- [ ] 2. On shutdown, readiness flips to failing (`503`), `server.Shutdown` runs with a deadline shorter than the grace period, background worker(s) drain, and the DB resource closes after the server and workers finish.
- [ ] 3. Test under `-race` fires a slow request, triggers shutdown while that request is in flight (before it touches the DB), and asserts readiness reports `503` (checked on the handler or before listener close), the in-flight request still finishes `200` using the DB, and shutdown completes cleanly before the deadline with no leaked goroutines.
- [ ] 4. Real `SIGTERM` run (WSL, Docker, or Unix subprocess test) sends `SIGTERM` during an in-flight slow request and shows the request completes and the process exits `0` before the deadline.
- [ ] 5. `go vet ./...` and `go test -race ./16-graceful-shutdown/...` pass cleanly.

## How to run

    go vet ./...
    go test -race -v ./16-graceful-shutdown/...

## Hints
