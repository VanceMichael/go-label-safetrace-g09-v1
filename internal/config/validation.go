package config

import (
	"fmt"
	"strings"
)

func (c Config) Validate() error {
	if strings.TrimSpace(c.Address) == "" {
		return fmt.Errorf("address is required")
	}
	if strings.TrimSpace(c.DatabasePath) == "" {
		return fmt.Errorf("database path is required")
	}
	if c.SessionTTL <= 0 || c.WorkerInterval <= 0 || c.WorkerLease <= 0 {
		return fmt.Errorf("durations must be positive")
	}
	if strings.TrimSpace(c.MigrationsPath) == "" {
		return fmt.Errorf("migrations path is required")
	}
	return nil
}
func (c Config) IsProductionSafe() bool {
	return c.BootstrapPassword != "change-me-now" && c.DatabasePath != "memory"
}
func (c Config) Summary() map[string]string {
	return map[string]string{"address": c.Address, "database_path": c.DatabasePath, "migrations": c.MigrationsPath, "session_ttl": c.SessionTTL.String(), "worker_interval": c.WorkerInterval.String(), "worker_lease": c.WorkerLease.String()}
}
