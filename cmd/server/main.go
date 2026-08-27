package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/auth"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/config"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/httpapi"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/worker"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(runHealthcheck())
	}
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	db, err := sqlite.Open(cfg.DatabasePath, cfg.MigrationsPath)
	if err != nil {
		logger.Error("open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()
	if err := auth.Bootstrap(context.Background(), db, cfg.BootstrapEmail, cfg.BootstrapPassword); err != nil {
		logger.Error("bootstrap", "error", err)
		os.Exit(1)
	}
	server := httpapi.New(db, cfg, logger)
	jobs := worker.New(db, cfg, logger)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go jobs.Run(ctx)
	httpServer := &http.Server{Addr: cfg.Address, Handler: server.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		logger.Info("server listening", "address", cfg.Address)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	jobs.Wait()
}

func runHealthcheck() int {
	address := os.Getenv("SAFETRACE_ADDRESS")
	if address == "" {
		address = ":8080"
	}
	if address[0] == ':' {
		address = "http://127.0.0.1" + address
	} else if len(address) < 7 || address[:4] != "http" {
		address = "http://" + address
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, address+"/healthz", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		return 1
	}
	_ = resp.Body.Close()
	return 0
}
