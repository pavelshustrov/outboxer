package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os/signal"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/pavelshustrov/outboxer/internal/api"
	"github.com/pavelshustrov/outboxer/internal/config"
	"github.com/pavelshustrov/outboxer/internal/database"
	"github.com/pavelshustrov/outboxer/internal/handlers"
	"github.com/pavelshustrov/outboxer/internal/metrics"
	"github.com/pavelshustrov/outboxer/internal/middleware"
	"github.com/pavelshustrov/outboxer/internal/repositories/jobs"
	"github.com/pavelshustrov/outboxer/internal/repositories/users"
	userservice "github.com/pavelshustrov/outboxer/internal/services/users"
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
		return fmt.Errorf("failed to create connection pool: %w", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("failed to ping database: %w", err)
	}

	slog.Info("connected to database")

	slog.Info("running database migrations...")
	if err := database.RunMigrations(cfg.MigrationsPath, cfg.DatabaseURL); err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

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
	userRepo := users.NewRepo()
	jobRepo := jobs.NewRepo()

	userService := userservice.NewService(userRepo, jobRepo, transactor)

	// Setup HTTP routes
	strictServer := handlers.NewServer(userService)
	strictHandler := api.NewStrictHandler(strictServer, nil)

	mux := http.NewServeMux()
	api.HandlerFromMux(strictHandler, mux)
	mux.HandleFunc("GET /openapi.yaml", handlers.ServeSpec)

	server := &http.Server{
		Addr:         cfg.HTTPPort,
		Handler:      middleware.Logging(middleware.MetricsMiddleware(m, middleware.Recovery(mux))),
		ReadTimeout:  cfg.HTTPReadTimeout,
		WriteTimeout: cfg.HTTPWriteTimeout,
	}

	// Start HTTP server in background
	errCh := make(chan error, 1)
	go func() {
		slog.Info("starting HTTP server", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- fmt.Errorf("HTTP server error: %w", err)
		}
	}()

	// Wait for shutdown signal or server error
	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	slog.Info("shutting down server...")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("server shutdown error: %w", err)
	}

	slog.Info("server stopped")
	return nil
}
