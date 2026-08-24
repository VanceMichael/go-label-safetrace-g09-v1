package recall

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type ClosureSummary struct {
	RecallID                                    string
	Total, Pending, Claimed, Resolved, Released int
	Eligible                                    bool
}

func (s *Service) Summary(ctx context.Context, recallID string) (ClosureSummary, error) {
	summary := ClosureSummary{RecallID: recallID}
	rows, err := s.DB.QueryContext(ctx, `SELECT status,COUNT(*) FROM recall_targets WHERE recall_id=? GROUP BY status`, recallID)
	if err != nil {
		return summary, err
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return summary, err
		}
		summary.Total += count
		switch domain.TargetStatus(status) {
		case domain.TargetPending:
			summary.Pending = count
		case domain.TargetClaimed:
			summary.Claimed = count
		case domain.TargetResolved:
			summary.Resolved = count
		case domain.TargetReleased:
			summary.Released = count
		}
	}
	if err := rows.Err(); err != nil {
		return summary, err
	}
	summary.Eligible = summary.Total > 0 && summary.Pending == 0 && summary.Claimed == 0
	return summary, nil
}
func (s *Service) Reopen(ctx context.Context, recallID, actorID, orgID, requestID string) error {
	return s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status string
		var version int
		if err := tx.QueryRowContext(ctx, `SELECT status,version FROM recall_orders WHERE id=?`, recallID).Scan(&status, &version); errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		} else if err != nil {
			return err
		}
		if status != "closed" {
			return domain.ErrInvalidState
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM recall_targets WHERE recall_id=? AND status='resolved'`, recallID).Scan(new(int)); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE recall_orders SET status='resolving',closed_at=NULL,version=version+1 WHERE id=? AND version=?`, recallID, version)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(id,organization_id,actor_id,object_type,object_id,action,result,request_id,detail,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, domain.NewID("aud"), orgID, actorID, "recall", recallID, "reopen", "success", requestID, "{}", sqlite.FormatTime(time.Now()))
		return err
	})
}
func (s *Service) AssertClosable(ctx context.Context, recallID string) error {
	summary, err := s.Summary(ctx, recallID)
	if err != nil {
		return err
	}
	if !summary.Eligible {
		return fmt.Errorf("%w: targets remain unresolved", domain.ErrConflict)
	}
	return nil
}
