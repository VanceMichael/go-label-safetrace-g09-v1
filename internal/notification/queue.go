package notification

import (
	"context"
	"database/sql"
	"errors"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
	"time"
)

type Queue struct {
	DB  *sqlite.DB
	Now func() time.Time
}
type QueueItem struct {
	ID, TargetID, Channel, Status string
	Attempts                      int
	NextAttempt                   time.Time
}

func NewQueue(db *sqlite.DB) *Queue { return &Queue{DB: db, Now: time.Now} }
func (q *Queue) Claim(ctx context.Context, owner string, lease time.Duration) (QueueItem, error) {
	var item QueueItem
	now := q.Now().UTC()
	err := q.DB.Tx(ctx, func(tx *sql.Tx) error {
		var next string
		err := tx.QueryRowContext(ctx, `SELECT id,recall_target_id,channel,status,attempts,next_attempt_at FROM notifications WHERE status='pending' AND next_attempt_at<=? ORDER BY next_attempt_at,id LIMIT 1`, sqlite.FormatTime(now)).Scan(&item.ID, &item.TargetID, &item.Channel, &item.Status, &item.Attempts, &next)
		if errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err != nil {
			return err
		}
		item.NextAttempt = sqlite.TimeOrZero(next)
		res, err := tx.ExecContext(ctx, `UPDATE notifications SET attempts=attempts+1 WHERE id=? AND status='pending'`, item.ID)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		return nil
	})
	return item, err
}
func (q *Queue) Backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 8 {
		attempt = 8
	}
	return time.Duration(1<<attempt) * time.Second
}
func (q *Queue) Reschedule(ctx context.Context, id string, attempt int, cause error) error {
	if cause == nil {
		cause = errors.New("unknown error")
	}
	_, err := q.DB.ExecContext(ctx, `UPDATE notifications SET status='pending',next_attempt_at=?,last_error=? WHERE id=?`, sqlite.FormatTime(q.Now().Add(q.Backoff(attempt))), cause.Error(), id)
	return err
}
