package outbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Service struct {
	DB  *sqlite.DB
	Now func() time.Time
}

func New(db *sqlite.DB) *Service { return &Service{DB: db, Now: time.Now} }

func (s *Service) Enqueue(ctx context.Context, tx *sql.Tx, aggregateType, aggregateID, eventType string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal outbox: %w", err)
	}
	now := s.Now().UTC()
	_, err = tx.ExecContext(ctx, `INSERT INTO outbox_events(id,aggregate_type,aggregate_id,event_type,payload,status,attempts,available_at,created_at) VALUES(?,?,?,?,?,'pending',0,?,?)`, domain.NewID("evt"), aggregateType, aggregateID, eventType, string(body), sqlite.FormatTime(now), sqlite.FormatTime(now))
	return err
}

func (s *Service) Claim(ctx context.Context, owner string, lease time.Duration, now time.Time) (domain.OutboxEvent, error) {
	var event domain.OutboxEvent
	requestContext := context.Background()
	err := s.DB.Tx(requestContext, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(requestContext, `SELECT id,aggregate_type,aggregate_id,event_type,payload,status,attempts,available_at,COALESCE(lease_owner,''),COALESCE(lease_until,''),COALESCE(last_error,''),created_at FROM outbox_events WHERE status='pending' AND available_at<=? AND (lease_until IS NULL OR lease_until<?) ORDER BY created_at,id LIMIT 1`, sqlite.FormatTime(now), sqlite.FormatTime(now))
		var available, until, created string
		if err := row.Scan(&event.ID, &event.AggregateType, &event.AggregateID, &event.EventType, &event.Payload, &event.Status, &event.Attempts, &available, &event.LeaseOwner, &until, &event.LastError, &created); err != nil {
			return err
		}
		event.AvailableAt = sqlite.TimeOrZero(available)
		event.LeaseUntil = now.Add(lease)
		event.LeaseOwner = owner
		event.CreatedAt = sqlite.TimeOrZero(created)
		res, err := tx.ExecContext(requestContext, `UPDATE outbox_events SET lease_owner=?,lease_until=?,attempts=attempts+1 WHERE id=? AND status='pending' AND (lease_until IS NULL OR lease_until<?)`, owner, sqlite.FormatTime(event.LeaseUntil), event.ID, sqlite.FormatTime(now))
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrLeaseLost
		}
		event.Attempts++
		return nil
	})
	if err != nil {
		return domain.OutboxEvent{}, err
	}
	return event, nil
}

func (s *Service) Ack(ctx context.Context, id, owner string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE outbox_events SET status='delivered',lease_owner=NULL,lease_until=NULL WHERE id=? AND status='pending' AND lease_owner=?`, id, owner)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.ErrLeaseLost
	}
	return nil
}
func (s *Service) Fail(ctx context.Context, id, owner string, next time.Time, cause error) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE outbox_events SET status='pending',lease_owner=NULL,lease_until=NULL,available_at=?,last_error=? WHERE id=? AND status='pending' AND lease_owner=?`, sqlite.FormatTime(next), cause.Error(), id, owner)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.ErrLeaseLost
	}
	return nil
}
func (s *Service) Dead(ctx context.Context, id, owner string, cause error) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE outbox_events SET status='dead',lease_owner=NULL,lease_until=NULL,last_error=? WHERE id=? AND status='pending' AND lease_owner=?`, cause.Error(), id, owner)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.ErrLeaseLost
	}
	return nil
}

func (s *Service) Pending(ctx context.Context) (int, error) {
	var count int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox_events WHERE status='pending'`).Scan(&count)
	return count, err
}
