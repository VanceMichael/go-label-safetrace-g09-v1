package lease

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Manager struct {
	DB  *sqlite.DB
	Now func() time.Time
}
type Claim struct {
	ID, Owner string
	Version   int
	Until     time.Time
}

func New(db *sqlite.DB) *Manager { return &Manager{DB: db, Now: time.Now} }
func (m *Manager) ClaimTarget(ctx context.Context, table, id, owner string, lease time.Duration) (Claim, error) {
	if table != "recall_targets" && table != "jurisdiction_transfers" {
		return Claim{}, domain.ErrValidation
	}
	if lease <= 0 {
		lease = 30 * time.Second
	}
	now := m.Now().UTC()
	var claim Claim
	err := m.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status string
		var version int
		var oldOwner, oldLease string
		query := fmt.Sprintf("SELECT status,version,COALESCE(owner_id,''),COALESCE(lease_until,'') FROM %s WHERE id=?", table)
		if err := tx.QueryRowContext(ctx, query, id).Scan(&status, &version, &oldOwner, &oldLease); errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		} else if err != nil {
			return err
		}
		if status != "pending" && status != "proposed" {
			return domain.ErrInvalidState
		}
		nextStatus := "claimed"
		if status == "proposed" {
			nextStatus = "claimed"
		}
		until := now.Add(lease)
		update := fmt.Sprintf("UPDATE %s SET status=?,owner_id=?,lease_until=?,version=version+1 WHERE id=? AND status=? AND version=?", table)
		res, err := tx.ExecContext(ctx, update, nextStatus, owner, sqlite.FormatTime(until), id, status, version)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		claim = Claim{ID: id, Owner: owner, Version: version + 1, Until: until}
		return nil
	})
	return claim, err
}
func (m *Manager) Renew(ctx context.Context, table, id, owner string, version int, lease time.Duration) error {
	if lease <= 0 {
		lease = 30 * time.Second
	}
	until := m.Now().UTC().Add(lease)
	query := fmt.Sprintf("UPDATE %s SET lease_until=?,version=version+1 WHERE id=? AND owner_id=? AND version=?", table)
	res, err := m.DB.ExecContext(ctx, query, sqlite.FormatTime(until), id, owner, version)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.ErrLeaseLost
	}
	return nil
}
func (m *Manager) Release(ctx context.Context, table, id, owner string, version int) error {
	query := fmt.Sprintf("UPDATE %s SET owner_id=NULL,lease_until=NULL,version=version+1 WHERE id=? AND owner_id=? AND version=?", table)
	res, err := m.DB.ExecContext(ctx, query, id, owner, version)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		return domain.ErrLeaseLost
	}
	return nil
}
func (m *Manager) Reclaim(ctx context.Context, table string, now time.Time) (int64, error) {
	query := fmt.Sprintf("UPDATE %s SET status=CASE WHEN status='claimed' THEN CASE WHEN '%s'='recall_targets' THEN 'pending' ELSE 'proposed' END ELSE status END,owner_id=NULL,lease_until=NULL,version=version+1 WHERE status='claimed' AND lease_until<?", table, table)
	res, err := m.DB.ExecContext(ctx, query, sqlite.FormatTime(now))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
