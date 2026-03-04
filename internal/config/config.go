package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	DatabaseURL      string
	HTTPPort         string
	HTTPReadTimeout  time.Duration
	HTTPWriteTimeout time.Duration
	ShutdownTimeout  time.Duration
	MigrationsPath   string
	OutboxWorkers    int
	OutboxIdleTime   time.Duration
	OutboxReserveFor time.Duration
	LogLevel         string
	StatsdEnabled    bool
	StatsdAddress    string
	StatsdPrefix     string
}

// Load reads configuration from environment variables, applying defaults where
// variables are absent. Returns an error if any value is present but invalid.
func Load() (*Config, error) {
	workers, err := getInt("OUTBOX_WORKERS", 4)
	if err != nil {
		return nil, fmt.Errorf("OUTBOX_WORKERS: %w", err)
	}

	readTimeout, err := getDuration("HTTP_READ_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, fmt.Errorf("HTTP_READ_TIMEOUT: %w", err)
	}

	writeTimeout, err := getDuration("HTTP_WRITE_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, fmt.Errorf("HTTP_WRITE_TIMEOUT: %w", err)
	}

	shutdownTimeout, err := getDuration("SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, fmt.Errorf("SHUTDOWN_TIMEOUT: %w", err)
	}

	idleTime, err := getDuration("OUTBOX_IDLE_TIME", 500*time.Millisecond)
	if err != nil {
		return nil, fmt.Errorf("OUTBOX_IDLE_TIME: %w", err)
	}

	reserveFor, err := getDuration("OUTBOX_RESERVE_FOR", 5*time.Minute)
	if err != nil {
		return nil, fmt.Errorf("OUTBOX_RESERVE_FOR: %w", err)
	}

	return &Config{
		DatabaseURL:      getEnv("DATABASE_URL", "postgres://username:password@localhost:5432/outboxer?sslmode=disable"),
		HTTPPort:         getEnv("HTTP_PORT", ":8080"),
		HTTPReadTimeout:  readTimeout,
		HTTPWriteTimeout: writeTimeout,
		ShutdownTimeout:  shutdownTimeout,
		MigrationsPath:   getEnv("MIGRATIONS_PATH", "file://./db/migrations"),
		OutboxWorkers:    workers,
		OutboxIdleTime:   idleTime,
		OutboxReserveFor: reserveFor,
		LogLevel:         getEnv("LOG_LEVEL", "info"),
		StatsdEnabled:    getEnv("STATSD_ENABLED", "false") == "true",
		StatsdAddress:    getEnv("STATSD_ADDRESS", "localhost:8125"),
		StatsdPrefix:     getEnv("STATSD_PREFIX", "outboxer"),
	}, nil
}

// SetupLogger configures the global slog handler based on the given level string.
func SetupLogger(level string) {
	var l slog.Level
	switch level {
	case "debug":
		l = slog.LevelDebug
	case "warn":
		l = slog.LevelWarn
	case "error":
		l = slog.LevelError
	default:
		l = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: l})))
}

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func getInt(key string, defaultVal int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return defaultVal, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("invalid integer %q", v)
	}
	return n, nil
}

func getDuration(key string, defaultVal time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return defaultVal, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q", v)
	}
	return d, nil
}
