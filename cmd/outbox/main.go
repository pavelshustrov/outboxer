package main

import (
	"context"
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
		connString = "postgres://postgres:postgres@localhost:5432/outboxer?sslmode=disable"
	}

	pool, err := pgxpool.New(ctx, connString)
	if err != nil {
		return err
	}
	defer pool.Close()

	slog.Info("connected to database")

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

