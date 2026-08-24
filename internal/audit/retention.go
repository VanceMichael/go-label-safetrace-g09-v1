package audit

import (
	"context"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
	"time"
)

type Retention struct {
	DB  *sqlite.DB
	Now func() time.Time
}

func NewRetention(db *sqlite.DB) *Retention { return &Retention{DB: db, Now: time.Now} }
func (r *Retention) CountBefore(ctx context.Context, before time.Time) (int, error) {
	var n int
	err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE created_at<?`, sqlite.FormatTime(before)).Scan(&n)
	return n, err
}
func (r *Retention) DeleteBefore(ctx context.Context, before time.Time) (int64, error) {
	res, err := r.DB.ExecContext(ctx, `DELETE FROM audit_events WHERE created_at<?`, sqlite.FormatTime(before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
func (r *Retention) KeepRecent(ctx context.Context, objectID string, limit int) (int, error) {
	if limit <= 0 {
		limit = 100
	}
	var count int
	err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT id FROM audit_events WHERE object_id=? ORDER BY created_at DESC,id DESC LIMIT ?)`, objectID, limit).Scan(&count)
	return count, err
}
