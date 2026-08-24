package incident

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type CommandResult struct {
	Changed bool
	Version int
	Status  domain.IncidentStatus
}

func (s *Service) Contain(ctx context.Context, id, actorID, requestID string, expected int) (CommandResult, error) {
	return s.transition(ctx, id, actorID, requestID, domain.IncidentContained, expected)
}
func (s *Service) Close(ctx context.Context, id, actorID, requestID string, expected int) (CommandResult, error) {
	if err := s.ensureCloseable(ctx, id); err != nil {
		return CommandResult{}, err
	}
	return s.transition(ctx, id, actorID, requestID, domain.IncidentClosed, expected)
}
func (s *Service) ensureCloseable(ctx context.Context, id string) error {
	var status string
	if err := s.DB.QueryRowContext(ctx, `SELECT status FROM incidents WHERE id=?`, id).Scan(&status); errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	} else if err != nil {
		return err
	}
	if status != "contained" {
		return domain.ErrInvalidState
	}
	var open, pending int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM recall_targets rt JOIN recall_orders ro ON ro.id=rt.recall_id JOIN incidents i ON i.id=ro.incident_id WHERE i.id=? AND rt.status NOT IN ('resolved','released')`, id).Scan(&open); err != nil {
		return err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM samples sm JOIN lots l ON l.id=sm.lot_id WHERE l.incident_id=? AND sm.status!='concluded'`, id).Scan(&pending); err != nil {
		return err
	}
	if open > 0 || pending > 0 {
		return fmt.Errorf("%w: open targets=%d pending samples=%d", domain.ErrConflict, open, pending)
	}
	return nil
}
func (s *Service) transition(ctx context.Context, id, actorID, requestID string, next domain.IncidentStatus, expected int) (CommandResult, error) {
	result := CommandResult{}
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status, orgID string
		var version int
		if err := tx.QueryRowContext(ctx, `SELECT status,version,organization_id FROM incidents WHERE id=?`, id).Scan(&status, &version, &orgID); errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		} else if err != nil {
			return err
		}
		if expected > 0 && version != expected {
			return domain.ErrConflict
		}
		if !domain.IncidentStatus(status).CanMoveTo(next) {
			return domain.ErrInvalidState
		}
		closed := sqlite.NullString("")
		if next == domain.IncidentClosed {
			closed = sqlite.FormatTime(time.Now())
		}
		res, err := tx.ExecContext(ctx, `UPDATE incidents SET status=?,version=version+1,closed_at=? WHERE id=? AND version=?`, next, closed, id, version)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		result = CommandResult{Changed: true, Version: version + 1, Status: next}
		if err := s.Audit.Record(ctx, tx, orgID, actorID, "incident", id, "transition", "success", requestID, map[string]any{"from": status, "to": next}); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "incident", id, "incident.transitioned", result)
	})
	return result, err
}
