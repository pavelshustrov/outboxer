package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"

	"outboxer/internal/config"
	"outboxer/internal/database"
	"outboxer/internal/handlers"
	"outboxer/internal/repositories/jobs"
	"outboxer/internal/repositories/users"
	userservice "outboxer/internal/services/users"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}
	config.SetupLogger(cfg.LogLevel)

	ctx := context.Background()

	// Create database connection pool
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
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
	slog.Info("Running database migrations...")
	if err := database.RunMigrations(cfg.MigrationsPath, cfg.DatabaseURL); err != nil {
		log.Fatalf("Failed to run migrations: %v", err)
	}

	// Check migration status
	version, dirty, err := database.MigrationStatus(cfg.MigrationsPath, cfg.DatabaseURL)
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

	// Initialize user service
	userService := userservice.NewService(userRepo, jobRepo, transactor)

	// Initialize HTTP handlers
	userHandler := handlers.NewUserHandler(userService)

	// Setup HTTP routes
	mux := http.NewServeMux()
	mux.HandleFunc("/users", userHandler.CreateUser)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})

	// Create HTTP server
	server := &http.Server{
		Addr:         cfg.HTTPPort,
		Handler:      mux,
		ReadTimeout:  cfg.HTTPReadTimeout,
		WriteTimeout: cfg.HTTPWriteTimeout,
	}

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
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("Server shutdown error", "error", err)
	}

	slog.Info("Server stopped")
}
