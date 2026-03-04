package e2e

import (
	"context"
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

const migrationsPath = "file://../../db/migrations"

// SetupTestDB spins up a Postgres 16 container via testcontainers, runs
// migrations, and returns a connection pool. The returned cleanup function
// closes the pool and terminates the container.
func SetupTestDB() (*pgxpool.Pool, func()) {
	ctx := context.Background()

	container, err := postgres.Run(
		ctx,
		"postgres:16-alpine",
		postgres.WithDatabase(fmt.Sprintf("e2e_%s", uuid.New().String())),
		postgres.WithUsername(uuid.New().String()),
		postgres.WithPassword(uuid.New().String()),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		panic(fmt.Sprintf("failed to start postgres container: %v", err))
	}

	connStr, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		panic(fmt.Sprintf("failed to get connection string: %v", err))
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		panic(fmt.Sprintf("failed to create pool: %v", err))
	}

	m, err := migrate.New(migrationsPath, connStr)
	if err != nil {
		panic(fmt.Sprintf("failed to create migrator: %v", err))
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		panic(fmt.Sprintf("failed to run migrations: %v", err))
	}

	cleanup := func() {
		pool.Close()
		_ = testcontainers.TerminateContainer(container)
	}

	return pool, cleanup
}
