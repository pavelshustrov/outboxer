# CLAUDE.md — Patterns & Conventions

This file is the authoritative guide for AI agents and developers working in this codebase.
Follow every rule here exactly. When in doubt, check this file before writing any code.

---

## What This Project Is

A **transactional outbox pattern** implementation in Go. It ships two binaries:

- `cmd/server` — HTTP API (user creation, health check)
- `cmd/outbox` — background worker that reliably publishes outbox events

The pattern guarantees that database writes and event publishing are atomic: both happen in a
single transaction, or neither does.

---

## Module & Import Paths

The module name is `outboxer`. Always use this prefix for internal imports.

```go
// CORRECT
import "outboxer/internal/database"
import "outboxer/internal/repositories/users"

// WRONG — this module is not on GitHub
import "github.com/pashagolub/outboxer/internal/database"
```

---

## Build & Run Commands

```bash
# Build both binaries into bin/
make build

# Run HTTP server (loads .env automatically)
make run-server

# Run outbox worker
make run-outbox

# Copy .env.example → .env if .env is absent
make env

# Vet + format check
make lint

# Tests with race detector
make test-race

# Regenerate all code (OpenAPI + sqlc)
make generate

# Regenerate SQL code after editing queries in internal/dbgen/query.sql
sqlc generate

# Regenerate OpenAPI server code after editing api/openapi.yaml
go generate ./internal/api/...

# Run all tests
go test ./...

# Start Graphite + Grafana monitoring stack
make monitoring

# Stop monitoring stack
make monitoring-down
```

---

## Configuration

All config is sourced from environment variables. `internal/config/config.go` is the
**single source of truth** — never hardcode values that belong there.

Both binaries call `godotenv.Load()` (silent if `.env` absent) then `config.Load()` at startup.

| Variable | Default | Used by |
|---|---|---|
| `DATABASE_URL` | `postgres://username:password@localhost:5432/outboxer?sslmode=disable` | both |
| `HTTP_PORT` | `:8080` | server |
| `HTTP_READ_TIMEOUT` | `10s` | server |
| `HTTP_WRITE_TIMEOUT` | `10s` | server |
| `SHUTDOWN_TIMEOUT` | `10s` | server |
| `MIGRATIONS_PATH` | `file://./migrations` | both |
| `OUTBOX_WORKERS` | `4` | outbox |
| `OUTBOX_IDLE_TIME` | `500ms` | outbox |
| `OUTBOX_RESERVE_FOR` | `5m` | outbox |
| `LOG_LEVEL` | `info` | both |
| `STATSD_ENABLED` | `false` | both |
| `STATSD_ADDRESS` | `localhost:8125` | both |
| `STATSD_PREFIX` | `outboxer` | both |
| `DB_USER` | `username` | docker-compose only |
| `DB_PASSWORD` | `password` | docker-compose only |
| `DB_NAME` | `outboxer` | docker-compose only |

Copy `.env.example` to `.env` and edit as needed (`make env` does this automatically).

---

## Architecture

```
cmd/
  server/main.go          HTTP server entry point
  outbox/main.go          Outbox worker entry point
internal/
  config/
    config.go             Env-var loading; single source of truth for all config
  database/
    transactor.go         RunInTx — wraps work in a DB transaction
    tx.go                 TxFromContext — extracts tx from context
    migrate.go            RunMigrations, MigrationStatus
  repositories/
    users/repo.go         User CRUD (no-arg constructor, uses TxFromContext)
    jobs/repo.go          Outbox job CRUD (no-arg constructor, uses TxFromContext)
  services/
    users/service.go      User creation service (calls RunInTx)
    outbox/
      service.go          Worker pool — polls & dispatches outbox jobs
      job.go              Job interface + DefaultJob base
      jobs/
        registry.go       In-memory job registry
        user_created/     Example job handler
  api/
    generate.go           go:generate directive for oapi-codegen
    api.gen.go            Generated OpenAPI server — DO NOT EDIT BY HAND
  metrics/
    metrics.go            Metrics interface, StatsD impl, noop, context helpers
  handlers/
    server.go             StrictServerInterface implementation
  dbgen/                  Generated SQL — DO NOT EDIT BY HAND
api/
  openapi.yaml            OpenAPI 3.0 specification (source of truth for HTTP API)
  oapi-codegen.yaml       Code generation config
migrations/               SQL migration files (golang-migrate format)
monitoring/
  grafana/
    provisioning/         Grafana datasource + dashboard provider configs
    dashboards/           Pre-built Grafana dashboard JSON
```

---

## The Transaction Pattern (Critical)

All writes that must be atomic use `transactor.RunInTx`. The transaction is stored in the
context and extracted by repositories via `database.TxFromContext`.

```go
// CORRECT — both writes are in the same transaction
err := transactor.RunInTx(ctx, func(txCtx context.Context) error {
    userID, err := userRepo.Create(txCtx, username)
    if err != nil {
        return err // triggers rollback
    }
    _, err = jobRepo.CreateJob(txCtx, "user.created", payload)
    return err // nil → commit, non-nil → rollback
})

// WRONG — using original ctx loses the transaction
err := transactor.RunInTx(ctx, func(txCtx context.Context) error {
    userID, err := userRepo.Create(ctx, username) // BUG: ctx, not txCtx
    ...
})
```

---

## Repository Pattern

Repositories have **no-arg constructors** — they extract the transaction from the context
themselves. Never pass a pool or tx directly.

```go
// CORRECT
userRepo := users.NewRepo()
jobRepo  := jobs.NewRepo()

// WRONG — constructors take no arguments
userRepo := users.NewRepo(pool)
```

Key signatures:

```go
// users/repo.go
func (r *Repo) Create(ctx context.Context, username string) (int64, error)

// jobs/repo.go
func (r *Repo) CreateJob(ctx context.Context, name string, payload []byte) (int64, error)
```

---

## Job Handler Pattern

Every job handler:
1. Embeds `outbox.DefaultJob` (provides `Timeout() 30s`, `MaxAttempts() 30`)
2. Implements `Name() string` — must be unique, used as the dispatch key
3. Implements `Handle(ctx context.Context, payload string) error`

```go
type Job struct {
    outbox.DefaultJob
}

func New() *Job { return &Job{} }

func (j *Job) Name() string { return "user.created" }

func (j *Job) Handle(ctx context.Context, payload string) error {
    var data UserCreatedPayload
    if err := json.Unmarshal([]byte(payload), &data); err != nil {
        return fmt.Errorf("unmarshal payload: %w", err)
    }
    // ... process event
    return nil
}

// Override defaults if needed:
func (j *Job) Timeout() time.Duration    { return 5 * time.Second }
func (j *Job) MaxAttempts() int          { return 3 }
```

---

## Adding a New Job (Checklist)

1. Create `internal/services/outbox/jobs/<job_name>/job.go`
2. Define a struct embedding `outbox.DefaultJob`
3. Implement `Name()` returning a unique string (e.g. `"order.placed"`)
4. Implement `Handle(ctx, payload string) error` — unmarshal payload, do work
5. Add a `New()` constructor
6. In `cmd/outbox/main.go`, register: `registry.MustRegister(<job_name>.New())`
7. In the service that creates the event, call `jobRepo.CreateJob(txCtx, "order.placed", payloadBytes)`
   inside a `RunInTx` block

---

## Database & sqlc

Generated code lives in `internal/dbgen/`. **Never edit files there by hand.**

Workflow for schema/query changes:

1. Add a migration file in `migrations/`
2. Edit `internal/dbgen/query.sql` (or schema)
3. Run `sqlc generate`
4. Commit both the migration and the regenerated `internal/dbgen/` files

---

## OpenAPI & oapi-codegen

The HTTP API is defined in `api/openapi.yaml` (source of truth). Server code is generated by
`oapi-codegen` into `internal/api/api.gen.go`. **Never edit generated files by hand.**

Workflow for API changes:

1. Edit `api/openapi.yaml`
2. Run `go generate ./internal/api/...` (or `make generate`)
3. Update `internal/handlers/server.go` to implement any new/changed interface methods
4. Commit both the spec and the regenerated `internal/api/` files

The server implements `api.StrictServerInterface` — handlers return typed response objects
(e.g. `api.CreateUser201JSONResponse`) instead of writing to `http.ResponseWriter`.

---

## Error Handling Rules

- Wrap errors with context using `%w`: `fmt.Errorf("create user: %w", err)`
- Use sentinel errors for known failure modes
- `log.Fatal` / `log.Fatalf` only in `main()` — never in library code
- Return errors up the call stack; let `main` decide how to handle them
- Use `slog` for structured logging everywhere

---

## Code Style

- Format with `gofmt` (enforced by `make lint`)
- Vet with `go vet` (enforced by `make lint`)
- Import groups: stdlib → external → internal (blank-line separated)
- First parameter is always `ctx context.Context` for functions that do I/O
- Define interfaces in the **consuming** package, not the providing package
- Keep interfaces small — one or two methods is ideal

---

## Testing

- Integration tests use `testcontainers-go` to spin up real Postgres
- Unit tests use `testify/mock` for interface mocks
- Always run with race detector in CI: `make test-race`
- Test files live alongside the code they test (`foo_test.go` next to `foo.go`)

---

## Metrics

The `Metrics` interface is defined in `internal/metrics/metrics.go`. It wraps StatsD
(`gopkg.in/alexcesaro/statsd.v2`) behind an abstraction with a no-op fallback.

### Context Pattern

Metrics follow the same context pattern as transactions. The `Metrics` instance is injected
into context at the entry point and extracted by services via `metrics.FromContext(ctx)`.

```go
// In main / middleware — inject metrics into context
ctx = metrics.WithMetrics(ctx, m)

// In services — extract from context (returns noop if absent)
m := metrics.FromContext(ctx)
m.Increment("some.metric")
```

For HTTP requests, `middleware.MetricsMiddleware` injects metrics into the request context
and records HTTP request count/duration automatically.

For the outbox worker, metrics are injected into context in `cmd/outbox/main.go` before
calling `service.Run(ctx)`.

### Metric Naming Convention

Format: `<prefix>.<category>.<metric>.<tag1>.<tag2>`

Tags are encoded as Graphite-compatible dot-separated path suffixes using `WithTags()`:
```go
m.WithTags("GET", "/users", "200").Increment("http.request.count")
// → outboxer.http.request.count.GET.users.200
```

### Rules

- **All business scenarios and service operations must be covered with metrics**
- No metrics in repositories — they are pure data access
- Services extract metrics from context, never accept them as constructor parameters
- Always use `metrics.FromContext(ctx)` — it returns a safe noop if no metrics are configured

### Adding Metrics to a New Service

1. Call `metrics.FromContext(ctx)` at the start of the method
2. Use `WithTags()` to add relevant dimensions (operation name, status, etc.)
3. Emit `Increment` for counts, `Timing` for durations
4. No constructor changes needed — context carries the metrics

### Local Monitoring

```bash
make monitoring           # Start Graphite + Grafana containers
# Open Grafana at http://localhost:3000 (admin/admin)
make monitoring-down      # Stop monitoring containers
```

---

## What Not To Do

- **Don't** import `github.com/pashagolub/outboxer/...` — the module is just `outboxer`
- **Don't** edit `internal/dbgen/` by hand — run `sqlc generate` instead
- **Don't** edit `internal/api/api.gen.go` by hand — run `go generate ./internal/api/...` instead
- **Don't** call repositories with a pool or transaction — use the no-arg constructor and pass `txCtx`
- **Don't** use the original `ctx` inside a `RunInTx` callback — always use `txCtx`
- **Don't** hardcode timeouts, ports, or connection strings — put them in `internal/config/config.go`
- **Don't** call `log.Fatal` outside of `main()`
- **Don't** register the same job name twice — `MustRegister` panics on duplicates
- **Don't** forget to marshal job payloads to `[]byte` before calling `CreateJob`

---


# Interaction Style

* Be direct and honest.
* Skip unnecessary acknowledgments.
* Correct me when I'm wrong and explain why.
* Suggest better alternatives if my ideas can be improved.
* Focus on accuracy and efficiency.
* Challenge my assumptions when needed.
* Prioritize quality information and directness.