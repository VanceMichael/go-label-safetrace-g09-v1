package trace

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

func (s *Service) Hold(ctx context.Context, lotID, actorID, requestID string, expectedVersion int) (domain.Lot, error) {
	var lot domain.Lot
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status, created string
		err := tx.QueryRowContext(ctx, `SELECT id,incident_id,external_ref,origin,status,version,created_at FROM lots WHERE id=?`, lotID).Scan(&lot.ID, &lot.IncidentID, &lot.ExternalRef, &lot.Origin, &status, &lot.Version, &created)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		lot.Status = domain.LotStatus(status)
		lot.CreatedAt = sqlite.TimeOrZero(created)
		if expectedVersion > 0 && lot.Version != expectedVersion {
			return domain.ErrConflict
		}
		if !lot.Status.CanMoveTo(domain.LotHeld) {
			return domain.ErrInvalidState
		}
		var org string
		if err := tx.QueryRowContext(ctx, `SELECT organization_id FROM incidents WHERE id=?`, lot.IncidentID).Scan(&org); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE lots SET status='held',version=version+1 WHERE id=? AND version=?`, lotID, lot.Version)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		lot.Status = domain.LotHeld
		lot.Version++
		if err := s.Audit.Record(ctx, tx, org, actorID, "lot", lotID, "hold", "success", requestID, map[string]any{"version": lot.Version}); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "lot", lotID, "lot.held", lot)
	})
	return lot, err
}

func (s *Service) Release(ctx context.Context, lotID, actorID, requestID string) error {
	return s.move(ctx, lotID, actorID, requestID, domain.LotReleased, "lot.released")
}
func (s *Service) Dispose(ctx context.Context, lotID, actorID, requestID string) error {
	return s.move(ctx, lotID, actorID, requestID, domain.LotDisposed, "lot.disposed")
}
func (s *Service) move(ctx context.Context, lotID, actorID, requestID string, next domain.LotStatus, event string) error {
	return s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status, incidentID, org string
		var version int
		if err := tx.QueryRowContext(ctx, `SELECT status,incident_id,version FROM lots WHERE id=?`, lotID).Scan(&status, &incidentID, &version); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return domain.ErrNotFound
			}
			return err
		}
		if !domain.LotStatus(status).CanMoveTo(next) {
			return domain.ErrInvalidState
		}
		if err := tx.QueryRowContext(ctx, `SELECT organization_id FROM incidents WHERE id=?`, incidentID).Scan(&org); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE lots SET status=?,version=version+1 WHERE id=? AND version=?`, next, lotID, version)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		if err := s.Audit.Record(ctx, tx, org, actorID, "lot", lotID, "status.move", "success", requestID, map[string]string{"from": status, "to": string(next)}); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "lot", lotID, event, map[string]string{"status": string(next)})
	})
}

func (s *Service) Graph(ctx context.Context, lotID string) ([]domain.Lot, error) {
	queue := []string{lotID}
	seen := map[string]bool{}
	result := make([]domain.Lot, 0)
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if seen[current] {
			continue
		}
		seen[current] = true
		lot, err := s.get(ctx, current)
		if err != nil {
			return nil, err
		}
		result = append(result, lot)
		rows, err := s.DB.QueryContext(ctx, `SELECT child_lot_id FROM lot_links WHERE parent_lot_id=? UNION SELECT parent_lot_id FROM lot_links WHERE child_lot_id=?`, current, current)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var next string
			if err := rows.Scan(&next); err != nil {
				rows.Close()
				return nil, err
			}
			if !seen[next] {
				queue = append(queue, next)
			}
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return result, nil
}
func (s *Service) get(ctx context.Context, id string) (domain.Lot, error) {
	var lot domain.Lot
	var status, created string
	err := s.DB.QueryRowContext(ctx, `SELECT id,incident_id,external_ref,origin,status,version,created_at FROM lots WHERE id=?`, id).Scan(&lot.ID, &lot.IncidentID, &lot.ExternalRef, &lot.Origin, &status, &lot.Version, &created)
	lot.Status = domain.LotStatus(status)
	lot.CreatedAt = sqlite.TimeOrZero(created)
	return lot, err
}
func CountLots(ctx context.Context, db *sqlite.DB, incidentID string) (int, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM lots WHERE incident_id=?`, incidentID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count lots: %w", err)
	}
	return n, nil
}
