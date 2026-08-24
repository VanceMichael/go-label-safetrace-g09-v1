package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
	"strings"
)

type IntegrityReport struct {
	ObjectID string
	Events   int
	Digest   string
	Complete bool
}

func (s *Service) Integrity(ctx context.Context, objectType, objectID string) (IntegrityReport, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,action,result,request_id,detail,created_at FROM audit_events WHERE object_type=? AND object_id=? ORDER BY created_at,id`, objectType, objectID)
	if err != nil {
		return IntegrityReport{}, err
	}
	defer rows.Close()
	hash := sha256.New()
	report := IntegrityReport{ObjectID: objectID}
	for rows.Next() {
		var id, action, result, requestID, detail, created string
		if err := rows.Scan(&id, &action, &result, &requestID, &detail, &created); err != nil {
			return report, err
		}
		line := strings.Join([]string{id, action, result, requestID, detail, created}, "\x00")
		_, _ = hash.Write([]byte(line))
		_, _ = hash.Write([]byte("\n"))
		report.Events++
		if result != "success" && result != "failure" {
			return report, fmt.Errorf("%w: unknown audit result", domain.ErrConflict)
		}
	}
	if err := rows.Err(); err != nil {
		return report, err
	}
	report.Digest = hex.EncodeToString(hash.Sum(nil))
	report.Complete = report.Events > 0
	return report, nil
}
func (s *Service) RequireSuccess(ctx context.Context, objectType, objectID string) error {
	report, err := s.Integrity(ctx, objectType, objectID)
	if err != nil {
		return err
	}
	if !report.Complete {
		return domain.ErrNotFound
	}
	var failed int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE object_type=? AND object_id=? AND result!='success'`, objectType, objectID).Scan(&failed); err != nil {
		return err
	}
	if failed > 0 {
		return fmt.Errorf("%w: audit contains %d failures", domain.ErrConflict, failed)
	}
	return nil
}
func (s *Service) Digest(ctx context.Context, objectType, objectID string) (string, error) {
	report, err := s.Integrity(ctx, objectType, objectID)
	return report.Digest, err
}

var _ = sqlite.FormatTime
