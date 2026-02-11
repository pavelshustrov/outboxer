package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"outboxer/internal/database"
	"outboxer/internal/handlers"
	"outboxer/internal/repositories/jobs"
	"outboxer/internal/repositories/users"
	"outboxer/internal/services/outbox"
	outboxjobs "outboxer/internal/services/outbox/jobs"
	"outboxer/internal/services/outbox/jobs/user_created"
	userservice "outboxer/internal/services/users"
)

func main() {
	ctx := context.Background()

	// Get database URL from environment
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL environment variable is required")
	}

	// Create database connection pool
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("Failed to create connection pool: %v", err)
	}
	defer pool.Close()

	// Verify database connection
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}

	slog.Info("Connected to database")

	// Run migrations
	const migrationsPath = "file://./migrations"
	slog.Info("Running database migrations...")
	if err := database.RunMigrations(migrationsPath, dbURL); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	// Check migration status
	version, dirty, err := database.MigrationStatus(migrationsPath, dbURL)
	if err != nil {
		slog.Warn("Failed to get migration status", "error", err)
	} else if dirty {
		log.Fatalf("Database is in dirty state at version %d - manual intervention required", version)
	} else {
		slog.Info("Migrations completed", "version", version)
	}

	// Initialize repositories
	transactor := database.NewTransactor(pool)
	userRepo := users.NewRepo()
	jobRepo := jobs.NewRepo()

	// Create and populate job registry
	registry := outboxjobs.NewRegistry()
	registry.MustRegister(user_created.New())

	// Initialize outbox service
	outboxService, err := outbox.NewService(outbox.Options{
		Workers:    4,
		IdleTime:   500 * time.Millisecond,
		ReserveFor: 30 * time.Second,
		JobRepo:    jobRepo,
		Transactor: transactor,
	})
	if err != nil {
		log.Fatalf("Failed to create outbox service: %v", err)
	}

	// Register all jobs with outbox service
	for _, job := range registry.GetAll() {
		outboxService.MustRegisterJob(job)
	}

	// Initialize user service
	userService := userservice.NewService(userRepo, jobRepo, transactor)

	// Initialize HTTP handlers
	userHandler := handlers.NewUserHandler(userService)

	// Setup HTTP routes
	mux := http.NewServeMux()
	mux.HandleFunc("/users", userHandler.CreateUser)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Create HTTP server
	server := &http.Server{
		Addr:         ":8080",
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	// Start outbox service in background
	outboxCtx, outboxCancel := context.WithCancel(ctx)
	defer outboxCancel()

	go func() {
		slog.Info("Starting outbox service")
		if err := outboxService.Run(outboxCtx); err != nil {
			slog.Error("Outbox service error", "error", err)
		}
	}()

	// Start HTTP server in background
	go func() {
		slog.Info("Starting HTTP server", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	slog.Info("Shutting down server...")

	// Graceful shutdown with timeout
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	// Shutdown HTTP server
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("Server shutdown error", "error", err)
	}

	// Stop outbox service
	outboxCancel()

	slog.Info("Server stopped")
}
