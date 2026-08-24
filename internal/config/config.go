package config

import (
	"os"
	"time"
)

type Config struct {
	Address           string
	DatabasePath      string
	MigrationsPath    string
	SessionTTL        time.Duration
	WorkerInterval    time.Duration
	WorkerLease       time.Duration
	WebhookURL        string
	BootstrapEmail    string
	BootstrapPassword string
}

func Load() Config {
	return Config{
		Address:           env("SAFETRACE_ADDRESS", ":8080"),
		DatabasePath:      env("SAFETRACE_DATABASE_PATH", "./safetrace.db"),
		MigrationsPath:    env("SAFETRACE_MIGRATIONS", "migrations"),
		SessionTTL:        durationEnv("SAFETRACE_SESSION_TTL", 8*time.Hour),
		WorkerInterval:    durationEnv("SAFETRACE_WORKER_INTERVAL", 2*time.Second),
		WorkerLease:       durationEnv("SAFETRACE_WORKER_LEASE", 30*time.Second),
		WebhookURL:        os.Getenv("SAFETRACE_WEBHOOK_URL"),
		BootstrapEmail:    env("SAFETRACE_BOOTSTRAP_EMAIL", "admin@safetrace.local"),
		BootstrapPassword: env("SAFETRACE_BOOTSTRAP_PASSWORD", "change-me-now"),
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		return fallback
	}
	return duration
}
