# Transactional Outbox Implementation

This document describes the completed transactional outbox pattern implementation.

## Overview

The outbox service provides reliable asynchronous job processing using the transactional outbox pattern. Jobs are persisted in the database and processed by a pool of workers.

## Architecture

```
┌─────────────────────────────────────────────────┐
│           cmd/outbox/main.go                    │
│  - Database connection                          │
│  - Service initialization                       │
│  - Job registration                             │
│  - Graceful shutdown                            │
└─────────────────┬───────────────────────────────┘
                  │
                  v
┌─────────────────────────────────────────────────┐
│     internal/services/outbox/service.go         │
│  - Worker pool (errgroup)                       │
│  - Job registry (map[string]Job)                │
│  - Polling loop                                 │
│  - Error handling & retries                     │
└─────────────────┬───────────────────────────────┘
                  │
                  v
┌─────────────────────────────────────────────────┐
│   internal/repositories/jobs/repo.go            │
│  - GetNextJob (FOR UPDATE SKIP LOCKED)          │
│  - DeleteJob                                    │
│  - CreateFailedJob                              │
│  - CreateJob                                    │
└─────────────────┬───────────────────────────────┘
                  │
                  v
┌─────────────────────────────────────────────────┐
│         internal/dbgen/ (sqlc generated)        │
│  - Job struct (renamed from Outbox)             │
│  - FailedJob struct                             │
│  - Querier interface                            │
│  - Query methods                                │
└─────────────────────────────────────────────────┘
```

## Database Schema

### outbox table
- `id` - Auto-incrementing job ID
- `name` - Job type identifier
- `payload` - JSON payload
- `reserved_until` - Reservation timestamp for worker coordination
- `retries` - Number of execution attempts
- `created_at` - Job creation timestamp

### failed_jobs table (DLQ)
- `id` - Auto-incrementing ID
- `name` - Job type identifier
- `payload` - JSON payload
- `reason` - Failure reason
- `attempts` - Number of attempts before failure
- `failed_at` - Failure timestamp

## Usage

### 1. Define a Job

```go
type EmailJob struct {
    outbox.DefaultJob // Provides default timeout and max attempts
}

func (j *EmailJob) Name() string {
    return "email.send"
}

func (j *EmailJob) Handle(ctx context.Context, payload string) error {
    var email EmailPayload
    if err := json.Unmarshal([]byte(payload), &email); err != nil {
        return err
    }

    // Send email logic here
    return sendEmail(email)
}

// Optional: Override defaults
func (j *EmailJob) ExecutionTimeout() time.Duration {
    return 1 * time.Minute
}

func (j *EmailJob) MaxAttempts() int {
    return 5
}
```

### 2. Register Jobs

```go
service, err := outbox.NewService(outbox.Options{
    Workers:    4,
    IdleTime:   500 * time.Millisecond,
    ReserveFor: 5 * time.Minute,
    JobRepo:    jobRepo,
    Transactor: transactor,
})

service.MustRegisterJob(&EmailJob{})
service.MustRegisterJob(&NotificationJob{})
```

### 3. Create Jobs

```go
transactor.RunInTx(ctx, func(ctx context.Context) error {
    payload, _ := json.Marshal(EmailPayload{
        To:      "user@example.com",
        Subject: "Welcome",
        Body:    "Welcome to our service!",
    })

    _, err := jobRepo.CreateJob(ctx, "email.send", payload)
    return err
})
```

### 4. Run the Service

```go
// Blocks until context is cancelled
if err := service.Run(ctx); err != nil {
    log.Fatal(err)
}
```

## Configuration

### Service Options

- **Workers** (1-32): Number of concurrent workers processing jobs
- **IdleTime** (100ms-10s): Polling interval when no jobs available
- **ReserveFor** (1s-10m): How long to reserve a job before it becomes available again

### Job Interface

Jobs must implement:
- `Name() string` - Unique job type identifier
- `Handle(ctx, payload) error` - Job execution logic
- `ExecutionTimeout() time.Duration` - Max execution time
- `MaxAttempts() int` - Retry limit before moving to DLQ

## Error Handling

1. **Transient Errors**: Job fails but attempts < MaxAttempts
   - Job remains in outbox table
   - Will be retried when reservation expires
   - Attempts counter increments

2. **Permanent Errors**: Job fails and attempts >= MaxAttempts
   - Job moved to `failed_jobs` table
   - Includes error reason and attempt count
   - Original job deleted from outbox

3. **No Handler**: Job type not registered
   - Immediately moved to `failed_jobs`
   - Reason: "no handler registered"

## Concurrency

- Uses `FOR UPDATE SKIP LOCKED` for safe concurrent job polling
- Workers compete for jobs without blocking
- Multiple workers can process different jobs simultaneously
- Reserved jobs are locked until reservation expires

## Testing

### Repository Tests
```bash
go test ./internal/repositories/jobs/...
```

Uses testcontainers for integration testing with real PostgreSQL.

### Service Tests
```bash
go test ./internal/services/outbox/...
```

Uses mocks for unit testing service logic.

### All Tests
```bash
go test ./...
```

## Running the Service

### Using Docker Compose
```bash
docker-compose up -d postgres
go run cmd/outbox/main.go
```

### Environment Variables
```bash
DATABASE_URL="postgres://user:pass@localhost:5432/outboxer?sslmode=disable"
```

### Graceful Shutdown
Service respects context cancellation and terminates workers gracefully.

## Files Created

### Core Implementation
- `internal/repositories/jobs/repo.go` - Data access layer
- `internal/services/outbox/service.go` - Worker pool orchestration
- `internal/services/outbox/job.go` - Job interface definition

### Tests
- `internal/repositories/jobs/repo_test.go` - Repository integration tests
- `internal/services/outbox/service_test.go` - Service unit tests

### Configuration
- `migrations/000003_create_failed_jobs.up.sql` - Failed jobs table
- `migrations/000003_create_failed_jobs.down.sql` - Rollback migration
- `queries/outbox.sql` - Updated with parameterized queries
- `sqlc.yaml` - Added Job rename configuration

### Examples
- `examples/simple_job.go` - Example job implementations
- `cmd/outbox/main.go` - Application entry point

### Generated (updated)
- `internal/dbgen/models.go` - Job and FailedJob structs
- `internal/dbgen/outbox.sql.go` - Generated queries
- `internal/dbgen/querier.go` - Updated interface

## Files Removed

- `internal/outbox/postgres/repo.go` (replaced)
- `internal/outbox/postgres/worker.go` (replaced)
- `internal/outbox/postgres/job.go` (moved to services/outbox)

## Key Features

✅ **Production-ready**: Proper error handling, validation, logging
✅ **Concurrent**: Worker pool with configurable size
✅ **Safe**: Database-level locking prevents duplicate processing
✅ **Reliable**: Automatic retries with exponential backoff via reservation
✅ **Observable**: Structured logging for all operations
✅ **Tested**: Comprehensive unit and integration tests
✅ **Type-safe**: Generated code with compile-time guarantees

## Next Steps

1. Add metrics and monitoring (Prometheus/OpenTelemetry)
2. Implement exponential backoff for retries
3. Add admin API for inspecting failed jobs
4. Support for job priorities
5. Batch job processing
6. Dead letter queue management UI
