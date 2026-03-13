package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/pavelshustrov/outboxer/internal/config"
	"github.com/pavelshustrov/outboxer/internal/database"
	"github.com/pavelshustrov/outboxer/internal/metrics"
	"github.com/pavelshustrov/outboxer/internal/repositories/jobs"
	"github.com/pavelshustrov/outboxer/internal/services/outbox"
	outboxjobs "github.com/pavelshustrov/outboxer/internal/services/outbox/jobs"
	"github.com/pavelshustrov/outboxer/internal/services/outbox/jobs/user_created"
)

func main() {
	_ = godotenv.Load()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	config.SetupLogger(cfg.LogLevel)

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	slog.Info("connected to database")

	// Run migrations
	slog.Info("running database migrations...")
	if err := database.RunMigrations(cfg.MigrationsPath, cfg.DatabaseURL); err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	// Check migration status
	version, dirty, err := database.MigrationStatus(cfg.MigrationsPath, cfg.DatabaseURL)
	if err != nil {
		slog.Warn("failed to get migration status", "error", err)
	} else if dirty {
		return fmt.Errorf("database is in dirty state at version %d", version)
	} else {
		slog.Info("migrations completed", "version", version)
	}

	// Initialize metrics
	var m metrics.Metrics
	if cfg.StatsdEnabled {
		m, err = metrics.New(metrics.Options{
			Address: cfg.StatsdAddress,
			Prefix:  cfg.StatsdPrefix,
		})
		if err != nil {
			return fmt.Errorf("failed to create metrics client: %w", err)
		}
		slog.Info("metrics enabled", "address", cfg.StatsdAddress, "prefix", cfg.StatsdPrefix)
	} else {
		m = metrics.NewNoop()
	}
	defer m.Close()

	// Initialize dependencies
	transactor := database.NewTransactor(pool)
	jobRepo := jobs.NewRepo()

	// Inject metrics into context
	ctx = metrics.WithMetrics(ctx, m)

	// Create outbox service
	service, err := outbox.NewService(outbox.Options{
		Workers:    cfg.OutboxWorkers,
		IdleTime:   cfg.OutboxIdleTime,
		ReserveFor: cfg.OutboxReserveFor,
		JobRepo:    jobRepo,
		Transactor: transactor,
	})
	if err != nil {
		return err
	}

	// Register jobs
	registry := outboxjobs.NewRegistry()
	registry.MustRegister(user_created.New())
	for _, job := range registry.GetAll() {
		service.MustRegisterJob(job)
	}

	slog.Info("starting outbox service", "workers", cfg.OutboxWorkers)

	// Run service
	return service.Run(ctx)
}
