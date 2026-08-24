package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/config"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/jurisdiction"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/notification"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/outbox"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Runner struct {
	DB            *sqlite.DB
	Config        config.Config
	Logger        *slog.Logger
	Outbox        *outbox.Service
	Notifications *notification.Service
	Sender        notification.Sender
	owner         string
	wg            sync.WaitGroup
}

func New(db *sqlite.DB, cfg config.Config, logger *slog.Logger) *Runner {
	events := outbox.New(db)
	return &Runner{DB: db, Config: cfg, Logger: logger, Outbox: events, Notifications: notification.New(db, nil, events), Sender: notification.NewWebhookSender(cfg.WebhookURL), owner: domain.NewID("worker")}
}

func (r *Runner) Run(ctx context.Context) {
	r.wg.Add(1)
	defer r.wg.Done()
	ticker := time.NewTicker(r.Config.WorkerInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.tick(ctx)
		}
	}
}
func (r *Runner) Wait() { r.wg.Wait() }
func (r *Runner) tick(ctx context.Context) {
	if err := ctx.Err(); err != nil {
		return
	}
	r.deliverOutbox(ctx)
	r.reclaimTransfers(ctx)
	r.expireSessions(ctx)
}

func (r *Runner) deliverOutbox(ctx context.Context) {
	event, err := r.Outbox.Claim(ctx, r.owner, r.Config.WorkerLease, time.Now().UTC())
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		r.Logger.Warn("claim outbox", "error", err)
		return
	}
	if event.EventType == "notification.requested" {
		var payload struct {
			TargetID string `json:"target_id"`
			Channel  string `json:"channel"`
		}
		if err := json.Unmarshal([]byte(event.Payload), &payload); err != nil {
			_ = r.Outbox.Dead(ctx, event.ID, r.owner, err)
			return
		}
		message := notification.Message{ID: event.ID, TargetID: payload.TargetID, Channel: payload.Channel}
		if err := r.Sender.Send(ctx, message); err != nil {
			if event.Attempts >= 5 {
				_ = r.Outbox.Dead(ctx, event.ID, r.owner, err)
			} else {
				_ = r.Outbox.Fail(ctx, event.ID, r.owner, time.Now().Add(backoff(event.Attempts)), err)
			}
			return
		}
	}
	if err := r.Outbox.Ack(ctx, event.ID, r.owner); err != nil {
		r.Logger.Warn("ack outbox", "event_id", event.ID, "error", err)
	}
}

func (r *Runner) reclaimTransfers(ctx context.Context) {
	service := jurisdiction.New(r.DB, nil, r.Outbox, r.Config.WorkerLease)
	count, err := service.ReclaimExpired(ctx, time.Now().UTC())
	if err != nil {
		r.Logger.Warn("reclaim transfers", "error", err)
	} else if count > 0 {
		r.Logger.Info("reclaimed transfers", "count", count)
	}
}
func (r *Runner) expireSessions(ctx context.Context) {
	_, err := r.DB.ExecContext(ctx, `UPDATE sessions SET revoked_at=expires_at WHERE revoked_at IS NULL AND expires_at<?`, sqlite.FormatTime(time.Now().UTC()))
	if err != nil {
		r.Logger.Warn("expire sessions", "error", err)
	}
}
func backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 6 {
		attempt = 6
	}
	return time.Duration(1<<attempt) * time.Second
}
