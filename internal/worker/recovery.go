package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Recovery struct {
	DB  *sqlite.DB
	Now func() time.Time
}

func NewRecovery(db *sqlite.DB) *Recovery { return &Recovery{DB: db, Now: time.Now} }
func (r *Recovery) Recover(ctx context.Context) (domain.Page[domain.OutboxEvent], error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT id,aggregate_type,aggregate_id,event_type,payload,status,attempts,available_at,COALESCE(lease_owner,''),COALESCE(lease_until,''),COALESCE(last_error,''),created_at FROM outbox_events WHERE status='pending' AND lease_until<? ORDER BY lease_until,id`, sqlite.FormatTime(r.Now()))
	if err != nil {
		return domain.Page[domain.OutboxEvent]{}, err
	}
	defer rows.Close()
	page := domain.Page[domain.OutboxEvent]{Limit: 100}
	for rows.Next() {
		var item domain.OutboxEvent
		var available, lease, created string
		if err := rows.Scan(&item.ID, &item.AggregateType, &item.AggregateID, &item.EventType, &item.Payload, &item.Status, &item.Attempts, &available, &item.LeaseOwner, &lease, &item.LastError, &created); err != nil {
			return page, err
		}
		item.AvailableAt = sqlite.TimeOrZero(available)
		item.LeaseUntil = sqlite.TimeOrZero(lease)
		item.CreatedAt = sqlite.TimeOrZero(created)
		page.Items = append(page.Items, item)
	}
	return page, rows.Err()
}
func (r *Recovery) Requeue(ctx context.Context, id string) error {
	res, err := r.DB.ExecContext(ctx, `UPDATE outbox_events SET status='pending',lease_owner=NULL,lease_until=NULL,available_at=?,last_error=NULL WHERE id=? AND status='pending'`, sqlite.FormatTime(r.Now()), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.ErrNotFound
	}
	return nil
}
func (r *Recovery) MarkTerminal(ctx context.Context, id string, cause error) error {
	if cause == nil {
		cause = errors.New("unknown worker failure")
	}
	res, err := r.DB.ExecContext(ctx, `UPDATE outbox_events SET status='dead',lease_owner=NULL,lease_until=NULL,last_error=? WHERE id=?`, cause.Error(), id)
	if err != nil {
		return fmt.Errorf("mark terminal: %w", err)
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.ErrNotFound
	}
	return nil
}
func (r *Recovery) PurgeDead(ctx context.Context, before time.Time) (int64, error) {
	res, err := r.DB.ExecContext(ctx, `DELETE FROM outbox_events WHERE status='dead' AND created_at<?`, sqlite.FormatTime(before))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
