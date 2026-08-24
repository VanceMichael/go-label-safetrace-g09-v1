package notification

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/audit"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/outbox"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Service struct {
	DB     *sqlite.DB
	Audit  *audit.Service
	Outbox *outbox.Service
	Now    func() time.Time
}

func New(db *sqlite.DB, a *audit.Service, o *outbox.Service) *Service {
	return &Service{DB: db, Audit: a, Outbox: o, Now: time.Now}
}

func (s *Service) ScheduleForRecall(ctx context.Context, recallID, actorID, orgID, requestID, channel string) (int, error) {
	if channel == "" {
		channel = "webhook"
	}
	count := 0
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status string
		if err := tx.QueryRowContext(ctx, `SELECT status FROM recall_orders WHERE id=?`, recallID).Scan(&status); errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		} else if err != nil {
			return err
		}
		if status != string(domain.RecallPublished) {
			return domain.ErrInvalidState
		}
		rows, err := tx.QueryContext(ctx, `SELECT id FROM recall_targets WHERE recall_id=? AND status='pending'`, recallID)
		if err != nil {
			return err
		}
		var targetIDs []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			targetIDs = append(targetIDs, id)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		now := s.Now().UTC()
		for _, targetID := range targetIDs {
			notificationID := domain.NewID("note")
			if _, err := tx.ExecContext(ctx, `INSERT INTO notifications(id,recall_target_id,channel,status,attempts,next_attempt_at) VALUES(?,?,?,'pending',0,?)`, notificationID, targetID, channel, sqlite.FormatTime(now)); err != nil {
				return err
			}
			if err := s.Outbox.Enqueue(ctx, tx, "notification", notificationID, "notification.requested", map[string]string{"target_id": targetID, "channel": channel}); err != nil {
				return err
			}
			count++
		}
		return s.Audit.Record(ctx, tx, orgID, actorID, "recall", recallID, "notifications.schedule", "success", requestID, map[string]int{"count": count})
	})
	return count, err
}

func (s *Service) MarkDelivered(ctx context.Context, id string) error {
	return s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var targetID string
		res, err := tx.ExecContext(ctx, `UPDATE notifications SET status='delivered',delivered_at=?,last_error=NULL WHERE id=? AND status='pending'`, sqlite.FormatTime(s.Now()), id)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		if err := tx.QueryRowContext(ctx, `SELECT recall_target_id FROM notifications WHERE id=?`, id).Scan(&targetID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE recall_targets SET notified_at=COALESCE(notified_at,?) WHERE id=?`, sqlite.FormatTime(s.Now()), targetID)
		return err
	})
}

func (s *Service) MarkFailed(ctx context.Context, id string, cause error, maxAttempts int) error {
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	return s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var attempts int
		if err := tx.QueryRowContext(ctx, `SELECT attempts FROM notifications WHERE id=?`, id).Scan(&attempts); err != nil {
			return err
		}
		attempts++
		status := "pending"
		if attempts >= maxAttempts {
			status = "dead"
		}
		delay := time.Duration(1<<min(attempts, 6)) * time.Second
		_, err := tx.ExecContext(ctx, `UPDATE notifications SET status=?,attempts=?,next_attempt_at=?,last_error=? WHERE id=?`, status, attempts, sqlite.FormatTime(s.Now().Add(delay)), cause.Error(), id)
		return err
	})
}

func (s *Service) Due(ctx context.Context, limit int) ([]domain.Notification, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id,recall_target_id,channel,status,attempts,next_attempt_at,COALESCE(last_error,''),COALESCE(delivered_at,'') FROM notifications WHERE status='pending' AND next_attempt_at<=? ORDER BY next_attempt_at,id LIMIT ?`, sqlite.FormatTime(s.Now()), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []domain.Notification
	for rows.Next() {
		var item domain.Notification
		var next, delivered string
		if err := rows.Scan(&item.ID, &item.RecallTargetID, &item.Channel, &item.Status, &item.Attempts, &next, &item.LastError, &delivered); err != nil {
			return nil, fmt.Errorf("scan notification: %w", err)
		}
		item.NextAttemptAt = sqlite.TimeOrZero(next)
		item.DeliveredAt = sqlite.TimeOrZero(delivered)
		result = append(result, item)
	}
	return result, sqlite.RequireRows(rows)
}
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
