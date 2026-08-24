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

type BatchResult struct {
	Attempted, Resolved, Failed int
	Errors                      map[string]string
}

func (s *Service) ResolveBatch(ctx context.Context, owner, actorID, orgID, requestID string, ids []string, action, proofPrefix string) (BatchResult, error) {
	result := BatchResult{Errors: map[string]string{}}
	if len(ids) == 0 {
		return result, domain.ErrValidation
	}
	for _, id := range ids {
		result.Attempted++
		_, err := s.Resolve(ctx, id, owner, actorID, orgID, requestID, action, proofPrefix+id, "batch-proof")
		if err != nil {
			result.Failed++
			result.Errors[id] = err.Error()
			continue
		}
		result.Resolved++
	}
	return result, nil
}
func (s *Service) ReleasePending(ctx context.Context, recallID, actorID, orgID, requestID string) (int, error) {
	var released int
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id,version FROM recall_targets WHERE recall_id=? AND status='pending'`, recallID)
		if err != nil {
			return err
		}
		var ids []string
		var versions []int
		for rows.Next() {
			var id string
			var version int
			if err := rows.Scan(&id, &version); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
			versions = append(versions, version)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for i, id := range ids {
			res, err := tx.ExecContext(ctx, `UPDATE recall_targets SET status='released',resolved_at=?,version=version+1 WHERE id=? AND version=? AND status='pending'`, sqlite.FormatTime(s.Now()), id, versions[i])
			if err != nil {
				return err
			}
			n, _ := res.RowsAffected()
			released += int(n)
		}
		if released > 0 {
			_, err := tx.ExecContext(ctx, `INSERT INTO audit_events(id,organization_id,actor_id,object_type,object_id,action,result,request_id,detail,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, domain.NewID("aud"), orgID, actorID, "recall", recallID, "release_pending", "success", requestID, fmt.Sprintf(`{"released":%d}`, released), sqlite.FormatTime(time.Now()))
			return err
		}
		return nil
	})
	return released, err
}
func (s *Service) ValidateTargetOwnership(ctx context.Context, targetID, owner string) error {
	var status, stored string
	err := s.DB.QueryRowContext(ctx, `SELECT status,COALESCE(owner_id,'') FROM recall_targets WHERE id=?`, targetID).Scan(&status, &stored)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != string(domain.TargetClaimed) || stored != owner {
		return domain.ErrLeaseLost
	}
	return nil
}
