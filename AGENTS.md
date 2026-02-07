# AGENTS.md - Developer Guide for AI Coding Agents

## Project Overview

This is a **boilerplate Go project** demonstrating best practices for microservice development with:
- Transaction management via context propagation
- Outbox pattern for reliable event publishing
- Type-safe database interactions using sqlc
- Testcontainers-based integration testing

**Current State:** Transaction pattern is implemented. Step #1 is to onboard sqlc and complete the user creation + outbox event flow.

**Vision:** Show AI agents how to structure Go code, manage database transactions, implement outbox pattern, and write comprehensive tests.

---

## Quick Start

### Prerequisites
- Go 1.23.0+
- Docker & Docker Compose
- sqlc (`go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest`)

### Setup
```bash
# Start PostgreSQL
docker-compose up -d

# Generate sqlc code (after sqlc.yaml is configured)
sqlc generate

# Run all tests
go test ./...

# Run the server example
go run cmd/server/main.go
```

---

## Build/Lint/Test Commands

### Build
```bash
# Build all packages
go build ./...

# Build specific binary
go build -o bin/server cmd/server/main.go
go build -o bin/outbox cmd/outbox/main.go
```

### Testing
```bash
# Run all tests
go test ./...

# Run all tests with verbose output
go test -v ./...

# Run tests in a specific package
go test ./internal/database

# Run a single test suite
go test -v -run TestStoreSuite ./internal/database

# Run a specific test within a suite
go test -v -run TestStoreSuite/TestPositiveScenario ./internal/database

# Run with race detector
go test -race ./...

# Run with coverage
go test -cover ./...
go test -coverprofile=coverage.out ./... && go tool cover -html=coverage.out
```

### Code Quality
```bash
# Format code
gofmt -w .

# Vet code
go vet ./...

# Run sqlc generation
sqlc generate

# Tidy dependencies
go mod tidy
```

---

## Project Structure

```
outboxer/
├── cmd/                          # Application entry points
│   ├── server/                   # Main server application
│   └── outbox/                   # Outbox worker process
├── internal/                     # Private application code
│   ├── database/                 # Transaction management (context-based)
│   │   ├── transactor.go         # RunInTx implementation
│   │   └── context.go            # Tx context helpers
│   ├── repositories/             # Data access layer (will use sqlc)
│   │   └── users/                # User repository
│   ├── outbox/                   # Outbox pattern implementation
│   │   └── postgres/             # PostgreSQL outbox
│   │       ├── repo.go           # Outbox repository
│   │       └── jobs/worker.go    # Background worker
│   ├── logger/                   # Logger context utilities
│   └── tsuites/                  # Test suites (testcontainers)
├── migrations/                   # SQL migrations (to be added)
├── queries/                      # sqlc query files (to be added)
├── docker-compose.yml            # Local development services
└── go.mod
```

---

## Code Style Guidelines

### Imports Organization
```go
import (
    // Standard library
    "context"
    "fmt"
    
    // External dependencies
    "github.com/jackc/pgx/v5"
    "github.com/stretchr/testify/require"
    
    // Internal packages
    "outboxer/internal/database"
    "outboxer/internal/repositories/users"
)
```

### Formatting
- Use `gofmt` (tabs, not spaces)
- Line length: aim for <120 characters, but not strict
- One blank line between logical sections

### Naming Conventions
- **Packages:** lowercase, single word (e.g., `database`, `users`)
- **Interfaces:** lowercase when defined near usage, PascalCase when exported
  ```go
  // Unexported interface near usage
  type transactor interface {
      Begin(ctx context.Context) (pgx.Tx, error)
  }
  
  // Exported struct
  type Transactor struct { ... }
  ```
- **Variables:** camelCase for local, PascalCase for exported
- **Functions:** PascalCase for exported, camelCase for unexported

### Error Handling
**ALWAYS wrap errors with context:**
```go
// Good
if err != nil {
    return fmt.Errorf("could not create user: %w", err)
}

// Bad
if err != nil {
    return err
}
```

**Use sentinel errors for domain-specific errors:**
```go
var (
    ErrNoJobFound = errors.New("no job found")
    ErrUserNotFound = errors.New("user not found")
)
```

### Context Usage
- **Context is ALWAYS the first parameter**
```go
func (r *Repo) Create(ctx context.Context, username string) (uint64, error)
```

- Use context for transaction propagation:
```go
tx := database.TxFromContext(ctx)
```

### Types & Dependencies
- Use interfaces for dependencies (dependency injection)
- Define interfaces at point of use, not with implementations
```go
type jobRepo interface {
    GetNextJob(ctx context.Context) (interface{}, error)
    DeleteJob(ctx context.Context, id int) error
}
```

---

## Architecture Patterns

### Transaction Management
Use `Transactor.RunInTx()` for transactional operations:

```go
transactor := database.NewTransactor(dbpool)

err := transactor.RunInTx(ctx, func(ctx context.Context) error {
    // All operations inside this function run in the same transaction
    // The transaction is stored in the context
    
    userID, err := userRepo.Create(ctx, "alice")
    if err != nil {
        return err // Transaction will rollback
    }
    
    err = outboxRepo.CreateEvent(ctx, "user_created", userID)
    if err != nil {
        return err // Transaction will rollback
    }
    
    return nil // Transaction will commit
})
```

**Key Points:**
- Nested `RunInTx` calls reuse the parent transaction
- Repositories extract `pgx.Tx` from context via `database.TxFromContext(ctx)`
- Automatic rollback on error, commit on success

### Repository Pattern
Repositories handle data access:

```go
type Repo struct {
    // No direct DB dependency - use transaction from context
}

func (r *Repo) Create(ctx context.Context, username string) (uint64, error) {
    var id uint64
    tx := database.TxFromContext(ctx)
    err := tx.QueryRow(ctx, 
        `INSERT INTO users(username) VALUES($1) RETURNING id`, 
        username,
    ).Scan(&id)
    if err != nil {
        return 0, fmt.Errorf("create user error: %w", err)
    }
    return id, nil
}
```

**With sqlc (target state):**
- Use generated methods instead of raw SQL
- Keep transaction-from-context pattern
- Pass `tx` to sqlc queries

### Outbox Pattern
For reliable event publishing:

1. **Write to business table + outbox table in same transaction**
2. **Background worker polls outbox table**
3. **Process event, then delete from outbox**

Example flow:
```go
// In transaction:
userID := userRepo.Create(ctx, "bob")
outboxRepo.CreateEvent(ctx, "user_created", userID)
// Both committed atomically

// Worker (separate process):
job := outboxRepo.GetNextJob(ctx)  // Locks row with FOR UPDATE SKIP LOCKED
processor.Process(ctx, job)         // Log: "user_created event processed"
outboxRepo.DeleteJob(ctx, job.ID)
```

---

## Database & sqlc

### Tables
Expected schema (to be created in migrations):

**users:**
```sql
CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    username VARCHAR(255) NOT NULL UNIQUE,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);
```

**outbox:**
```sql
CREATE TABLE outbox (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    payload JSONB NOT NULL,
    reserved_until TIMESTAMP NOT NULL DEFAULT NOW(),
    retries INT NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_outbox_reserved ON outbox(reserved_until) WHERE reserved_until < NOW();
```

### sqlc Configuration
Create `sqlc.yaml` in project root:
```yaml
version: "2"
sql:
  - engine: "postgresql"
    queries: "queries/"
    schema: "migrations/"
    gen:
      go:
        package: "dbgen"
        out: "internal/dbgen"
        emit_json_tags: true
        emit_prepared_queries: false
        emit_interface: true
        emit_exact_table_names: false
```

### Using sqlc Generated Code
```go
import "outboxer/internal/dbgen"

queries := dbgen.New(database.TxFromContext(ctx))
user, err := queries.CreateUser(ctx, username)
```

---

## Testing Conventions

### Integration Tests with testcontainers
Use `tsuites.DBSuite` for tests requiring a database:

```go
type MyRepoSuite struct {
    tsuites.DBSuite
}

func TestMyRepoSuite(t *testing.T) {
    suite.Run(t, &MyRepoSuite{DBSuite: tsuites.NewDBSuite("myrepo")})
}

func (s *MyRepoSuite) SetupSuite() {
    s.DBSuite.SetupSuite()
    // Run migrations here
}

func (s *MyRepoSuite) TearDownSuite() {
    s.DBSuite.TearDownSuite()
}

func (s *MyRepoSuite) TestCreateUser() {
    // Test implementation
    // Access DB via s.DBPool
}
```

### Test Naming
- Suite: `TestXxxSuite`
- Methods: `TestMethodName` (testify will run them)
- Use `require` for assertions that should stop test
- Use `assert` for assertions that should continue

---

## Current Roadmap

**Step 1 (In Progress): Onboard sqlc**
- [ ] Create `migrations/` directory with schema SQL
- [ ] Create `queries/` directory with sqlc queries
- [ ] Configure `sqlc.yaml`
- [ ] Generate code with `sqlc generate`
- [ ] Update repositories to use generated code

**Step 2: Complete Outbox Implementation**
- [ ] Implement user creation flow with outbox event
- [ ] Create event processor that logs "user_created event processed"
- [ ] Wire up background worker

**Step 3: Documentation & Examples**
- [ ] Add more example use cases
- [ ] Document common patterns
