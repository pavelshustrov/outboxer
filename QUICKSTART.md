# Quick Start Guide

## Prerequisites

- Go 1.24+
- PostgreSQL 16+
- Docker (for tests)

## Setup

### 1. Start PostgreSQL

```bash
docker-compose up -d postgres
```

### 2. Run Migrations

```bash
# Using golang-migrate CLI
migrate -path migrations -database "postgres://postgres:postgres@localhost:5432/outboxer?sslmode=disable" up

# Or let the app run them (if configured)
```

### 3. Build the Application

```bash
go build ./cmd/outbox
```

## Running the Service

### Basic Usage

```bash
# Set database connection
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/outboxer?sslmode=disable"

# Run the service
./outbox
```

### With Docker

```bash
docker-compose up
```

## Creating and Processing Jobs

### 1. Define a Job Handler

Create a file `internal/jobs/my_job.go`:

```go
package jobs

import (
    "context"
    "encoding/json"
    "log/slog"

    "outboxer/internal/services/outbox"
)

type MyJobPayload struct {
    UserID int    `json:"user_id"`
    Action string `json:"action"`
}

type MyJob struct {
    outbox.DefaultJob
}

func (j *MyJob) Name() string {
    return "my.job"
}

func (j *MyJob) Handle(ctx context.Context, payload string) error {
    var data MyJobPayload
    if err := json.Unmarshal([]byte(payload), &data); err != nil {
        return err
    }

    slog.Info("processing my job", "user_id", data.UserID, "action", data.Action)

    // Your business logic here

    return nil
}
```

### 2. Register the Job

Update `cmd/outbox/main.go`:

```go
import "outboxer/internal/jobs"

// In the run() function, before service.Run()
service.MustRegisterJob(&jobs.MyJob{})
```

### 3. Create Jobs from Your Application

```go
import (
    "context"
    "encoding/json"

    "outboxer/internal/database"
    "outboxer/internal/repositories/jobs"
)

func createJob(ctx context.Context, transactor *database.Transactor, jobRepo *jobs.Repo) error {
    return transactor.RunInTx(ctx, func(ctx context.Context) error {
        payload, err := json.Marshal(MyJobPayload{
            UserID: 123,
            Action: "send_welcome_email",
        })
        if err != nil {
            return err
        }

        _, err = jobRepo.CreateJob(ctx, "my.job", payload)
        return err
    })
}
```

### 4. Insert Job via SQL (for testing)

```sql
INSERT INTO outbox (name, payload)
VALUES ('my.job', '{"user_id": 123, "action": "test"}');
```

## Configuration

### Service Options

```go
service, err := outbox.NewService(outbox.Options{
    Workers:    4,                      // Number of concurrent workers
    IdleTime:   500 * time.Millisecond, // Polling interval
    ReserveFor: 5 * time.Minute,        // Job reservation duration
    JobRepo:    jobRepo,
    Transactor: transactor,
})
```

### Job Customization

```go
type CustomJob struct {
    outbox.DefaultJob
}

// Override execution timeout (default: 30s)
func (j *CustomJob) ExecutionTimeout() time.Duration {
    return 2 * time.Minute
}

// Override max retry attempts (default: 30)
func (j *CustomJob) MaxAttempts() int {
    return 5
}
```

## Monitoring

### Check Job Status

```sql
-- Active jobs
SELECT id, name, payload, retries, created_at, reserved_until
FROM outbox
ORDER BY created_at DESC;

-- Failed jobs
SELECT id, name, payload, reason, attempts, failed_at
FROM failed_jobs
ORDER BY failed_at DESC;
```

### Logs

The service outputs structured logs:

```
INFO worker started worker_id=0
INFO worker started worker_id=1
INFO executing job job_id=1 job_name=my.job attempt=1
INFO job completed successfully job_id=1 job_name=my.job
```

## Testing

### Run All Tests

```bash
go test ./...
```

### Run Specific Tests

```bash
# Repository tests (with PostgreSQL via testcontainers)
go test ./internal/repositories/jobs/... -v

# Service tests (unit tests with mocks)
go test ./internal/services/outbox/... -v
```

## Troubleshooting

### Jobs Not Processing

1. Check if workers are running:
   ```
   INFO worker started worker_id=0
   ```

2. Check job reservation:
   ```sql
   SELECT * FROM outbox WHERE reserved_until < NOW();
   ```

3. Verify job handler is registered:
   ```go
   service.MustRegisterJob(&MyJob{}) // Should not panic
   ```

### Jobs Failing

1. Check failed_jobs table:
   ```sql
   SELECT * FROM failed_jobs ORDER BY failed_at DESC LIMIT 10;
   ```

2. Check error logs:
   ```
   ERROR job execution failed job_id=1 error="..."
   ```

3. Common issues:
   - Invalid JSON payload
   - Job handler not registered
   - Business logic errors

### Database Connection Issues

```bash
# Test connection
psql "postgres://postgres:postgres@localhost:5432/outboxer?sslmode=disable"

# Check connection string
echo $DATABASE_URL
```

## Performance Tuning

### Worker Count

- **Low traffic**: 1-2 workers
- **Medium traffic**: 4-8 workers
- **High traffic**: 16-32 workers

### Idle Time

- **Low latency**: 100ms (higher CPU usage)
- **Balanced**: 500ms (recommended)
- **Resource efficient**: 1-2s

### Reservation Duration

- **Fast jobs**: 1-2 minutes
- **Normal jobs**: 5 minutes (recommended)
- **Long jobs**: 10 minutes

## Production Checklist

- [ ] Set proper DATABASE_URL
- [ ] Configure appropriate worker count
- [ ] Set up monitoring and alerting
- [ ] Configure log aggregation
- [ ] Set resource limits (CPU/memory)
- [ ] Enable graceful shutdown
- [ ] Monitor failed_jobs table
- [ ] Set up database backups
- [ ] Configure connection pooling
- [ ] Test failover scenarios

## Examples

See `examples/simple_job.go` for:
- EmailJob - Email sending
- NotificationJob - Push notifications

## Documentation

- [IMPLEMENTATION.md](IMPLEMENTATION.md) - Detailed architecture
- [STEP2_COMPLETE.md](STEP2_COMPLETE.md) - Implementation summary
- [AGENTS.md](AGENTS.md) - Original plan

## Support

For issues and questions, refer to the test files for usage examples:
- `internal/repositories/jobs/repo_test.go`
- `internal/services/outbox/service_test.go`
