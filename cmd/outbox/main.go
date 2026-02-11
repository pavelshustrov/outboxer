package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"outboxer/internal/database"
	"outboxer/internal/repositories/jobs"
	"outboxer/internal/services/outbox"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	// Database connection
	connString := os.Getenv("DATABASE_URL")
	if connString == "" {
		connString = "postgres://username:password@localhost:5432/outboxer?sslmode=disable"
	}

	pool, err := pgxpool.New(ctx, connString)
	if err != nil {
		return err
	}
	defer pool.Close()

	slog.Info("connected to database")

	// Run migrations
	const migrationsPath = "file://./migrations"
	slog.Info("running database migrations...")
	if err := database.RunMigrations(migrationsPath, connString); err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	// Check migration status
	version, dirty, err := database.MigrationStatus(migrationsPath, connString)
	if err != nil {
		slog.Warn("failed to get migration status", "error", err)
	} else if dirty {
		return fmt.Errorf("database is in dirty state at version %d", version)
	} else {
		slog.Info("migrations completed", "version", version)
	}

	// Initialize dependencies
	transactor := database.NewTransactor(pool)
	jobRepo := jobs.NewRepo()

	// Create outbox service
	service, err := outbox.NewService(outbox.Options{
		Workers:    4,
		IdleTime:   500 * time.Millisecond,
		ReserveFor: 5 * time.Minute,
		JobRepo:    jobRepo,
		Transactor: transactor,
	})
	if err != nil {
		return err
	}

	// Register jobs
	// Example jobs (uncomment to use):
	// service.MustRegisterJob(&examples.EmailJob{})
	// service.MustRegisterJob(&examples.NotificationJob{})

	slog.Info("starting outbox service", "workers", 4)

	// Run service
	return service.Run(ctx)
}
