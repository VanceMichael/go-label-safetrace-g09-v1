package sampling

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type BatchItem struct{ LotID, EvidenceURI, Payload string }
type BatchResult struct {
	Samples  []domain.Sample
	Rejected map[string]string
}

func (s *Service) CollectBatch(ctx context.Context, items []BatchItem, userID, orgID, requestID string) (BatchResult, error) {
	result := BatchResult{Rejected: map[string]string{}}
	if len(items) == 0 {
		return result, domain.ErrValidation
	}
	for _, item := range items {
		sample, err := s.Collect(ctx, CollectInput{LotID: item.LotID, UserID: userID, OrganizationID: orgID, EvidenceURI: item.EvidenceURI, Payload: item.Payload, RequestID: requestID})
		if err != nil {
			result.Rejected[item.LotID] = err.Error()
			continue
		}
		result.Samples = append(result.Samples, sample)
	}
	return result, nil
}
func (s *Service) CountByLot(ctx context.Context, lotID string) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM samples WHERE lot_id=?`, lotID).Scan(&n)
	return n, err
}
func (s *Service) Pending(ctx context.Context, incidentID string) ([]domain.Sample, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT s.id,s.lot_id,s.collected_by,s.status,s.evidence_uri,s.evidence_digest,s.version,s.collected_at,COALESCE(s.sealed_at,'') FROM samples s JOIN lots l ON l.id=s.lot_id WHERE l.incident_id=? AND s.status!='concluded' ORDER BY s.collected_at,s.id`, incidentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []domain.Sample
	for rows.Next() {
		var sample domain.Sample
		var status, collected, sealed string
		if err := rows.Scan(&sample.ID, &sample.LotID, &sample.CollectedBy, &status, &sample.EvidenceURI, &sample.EvidenceDigest, &sample.Version, &collected, &sealed); err != nil {
			return nil, err
		}
		sample.Status = domain.SampleStatus(status)
		sample.CollectedAt = sqlite.TimeOrZero(collected)
		sample.SealedAt = sqlite.TimeOrZero(sealed)
		result = append(result, sample)
	}
	return result, rows.Err()
}
func validateSampleBatch(ctx context.Context, tx *sql.Tx, items []BatchItem) error {
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if item.LotID == "" || item.EvidenceURI == "" {
			return fmt.Errorf("%w: batch item", domain.ErrValidation)
		}
		var status string
		if err := tx.QueryRowContext(ctx, `SELECT status FROM lots WHERE id=?`, item.LotID).Scan(&status); errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		} else if err != nil {
			return err
		}
		if status == string(domain.LotDisposed) {
			return domain.ErrInvalidState
		}
	}
	return nil
}
