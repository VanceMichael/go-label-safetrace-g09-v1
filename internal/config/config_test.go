package config

import (
	"os"
	"testing"
	"time"
)

func TestLoadUsesEnvironmentAndDefaults(t *testing.T) {
	t.Setenv("SAFETRACE_ADDRESS", ":9090")
	t.Setenv("SAFETRACE_SESSION_TTL", "2h")
	cfg := Load()
	if cfg.Address != ":9090" || cfg.SessionTTL != 2*time.Hour {
		t.Fatalf("cfg=%+v", cfg)
	}
	if cfg.MigrationsPath == "" || cfg.DatabasePath == "" {
		t.Fatal("defaults missing")
	}
}
func TestValidateAndProductionSafety(t *testing.T) {
	cfg := Load()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.IsProductionSafe() {
		t.Fatal("default bootstrap should not be production safe")
	}
	t.Setenv("SAFETRACE_BOOTSTRAP_PASSWORD", "long-random-secret")
	cfg = Load()
	if !cfg.IsProductionSafe() {
		t.Fatal("secure bootstrap rejected")
	}
	_ = os.Getenv("SAFETRACE_ADDRESS")
}
