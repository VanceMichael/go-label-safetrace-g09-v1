package sampling

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/audit"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/outbox"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type EvidenceStore interface {
	Put(context.Context, string, io.Reader) (string, error)
	Open(context.Context, string) (io.ReadCloser, error)
}
type Service struct {
	DB       *sqlite.DB
	Audit    *audit.Service
	Outbox   *outbox.Service
	Evidence EvidenceStore
	Now      func() time.Time
}

func New(db *sqlite.DB, a *audit.Service, o *outbox.Service, store EvidenceStore) *Service {
	return &Service{DB: db, Audit: a, Outbox: o, Evidence: store, Now: time.Now}
}

type CollectInput struct{ LotID, UserID, OrganizationID, EvidenceURI, Payload, RequestID string }

func (s *Service) Collect(ctx context.Context, in CollectInput) (domain.Sample, error) {
	if in.LotID == "" || in.UserID == "" || in.EvidenceURI == "" {
		return domain.Sample{}, domain.ErrValidation
	}
	now := s.Now().UTC()
	sum := sha256.Sum256([]byte(in.Payload))
	sample := domain.Sample{ID: domain.NewID("smp"), LotID: in.LotID, CollectedBy: in.UserID, EvidenceURI: in.EvidenceURI, EvidenceDigest: hex.EncodeToString(sum[:]), Status: domain.SampleCollected, Version: 1, CollectedAt: now}
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status string
		if err := tx.QueryRowContext(ctx, `SELECT status FROM lots WHERE id=?`, in.LotID).Scan(&status); errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		} else if err != nil {
			return err
		}
		if status != string(domain.LotSuspect) && status != string(domain.LotHeld) {
			return domain.ErrInvalidState
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO samples(id,lot_id,collected_by,status,evidence_uri,evidence_digest,version,collected_at) VALUES(?,?,?,?,?,?,?,?)`, sample.ID, sample.LotID, sample.CollectedBy, sample.Status, sample.EvidenceURI, sample.EvidenceDigest, 1, sqlite.FormatTime(now)); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, tx, in.OrganizationID, in.UserID, "sample", sample.ID, "collect", "success", in.RequestID, map[string]string{"lot_id": in.LotID}); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "sample", sample.ID, "sample.collected", sample)
	})
	return sample, err
}

func (s *Service) Seal(ctx context.Context, id, userID, orgID, requestID string) (domain.Sample, error) {
	var sample domain.Sample
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var status, collected string
		var sealedNull sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT lot_id,collected_by,status,evidence_uri,evidence_digest,version,collected_at,sealed_at FROM samples WHERE id=?`, id).Scan(&sample.LotID, &sample.CollectedBy, &status, &sample.EvidenceURI, &sample.EvidenceDigest, &sample.Version, &collected, &sealedNull)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		sample.ID = id
		sample.Status = domain.SampleStatus(status)
		sample.CollectedAt = sqlite.TimeOrZero(collected)
		sample.SealedAt = sqlite.TimeOrZero(sqlite.StringOrEmpty(sealedNull))
		if !sample.Status.CanMoveTo(domain.SampleSealed) {
			return domain.ErrInvalidState
		}
		// Re-check the request after the read so a cancellation that arrived while the
		// SELECT was in flight is honored before any mutation: the sample must stay
		// collected when the seal request is no longer active.
		if err := ctx.Err(); err != nil {
			return err
		}
		now := s.Now().UTC()
		res, err := tx.ExecContext(ctx, `UPDATE samples SET status='sealed',sealed_at=?,version=version+1 WHERE id=? AND version=?`, sqlite.FormatTime(now), id, sample.Version)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		sample.Status = domain.SampleSealed
		sample.SealedAt = now
		sample.Version++
		if err := s.Audit.Record(ctx, tx, orgID, userID, "sample", id, "seal", "success", requestID, map[string]string{"digest": sample.EvidenceDigest}); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "sample", id, "sample.sealed", sample)
	})
	return sample, err
}

func (s *Service) Send(ctx context.Context, id, userID, orgID, requestID string) error {
	return s.move(ctx, id, userID, orgID, requestID, domain.SampleSent, "sample.sent")
}
func (s *Service) move(ctx context.Context, id, userID, orgID, requestID string, next domain.SampleStatus, event string) error {
	return s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status string
		var version int
		if err := tx.QueryRowContext(ctx, `SELECT status,version FROM samples WHERE id=?`, id).Scan(&status, &version); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return domain.ErrNotFound
			}
			return err
		}
		if !domain.SampleStatus(status).CanMoveTo(next) {
			return domain.ErrInvalidState
		}
		res, err := tx.ExecContext(ctx, `UPDATE samples SET status=?,version=version+1 WHERE id=? AND version=?`, next, id, version)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		if err := s.Audit.Record(ctx, tx, orgID, userID, "sample", id, "status.move", "success", requestID, map[string]string{"to": string(next)}); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "sample", id, event, map[string]string{"status": string(next)})
	})
}

type ResultInput struct {
	SampleID, LaboratoryOrgID, Analyte, Conclusion, Unit, SignedBy string
	Value                                                          float64
	ActorID, RequestID                                             string
}

func (s *Service) AddResult(ctx context.Context, in ResultInput) (domain.LabResult, error) {
	if in.SampleID == "" || in.Analyte == "" || in.LaboratoryOrgID == "" {
		return domain.LabResult{}, domain.ErrValidation
	}
	now := s.Now().UTC()
	result := domain.LabResult{ID: domain.NewID("lab"), SampleID: in.SampleID, LaboratoryOrgID: in.LaboratoryOrgID, Analyte: in.Analyte, Conclusion: in.Conclusion, Unit: in.Unit, Value: in.Value, SignedBy: in.SignedBy, ReceivedAt: now}
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status string
		if err := tx.QueryRowContext(ctx, `SELECT status FROM samples WHERE id=?`, in.SampleID).Scan(&status); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return domain.ErrNotFound
			}
			return err
		}
		if status != string(domain.SampleSent) {
			return domain.ErrInvalidState
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO lab_results(id,sample_id,laboratory_org_id,conclusion,analyte,value,unit,signed_by,received_at) VALUES(?,?,?,?,?,?,?,?,?)`, result.ID, result.SampleID, result.LaboratoryOrgID, result.Conclusion, result.Analyte, result.Value, result.Unit, result.SignedBy, sqlite.FormatTime(now)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE samples SET status='concluded',version=version+1 WHERE id=? AND status='sent'`, in.SampleID); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, tx, in.LaboratoryOrgID, in.ActorID, "sample", in.SampleID, "result.receive", "success", in.RequestID, in); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "sample", in.SampleID, "sample.concluded", result)
	})
	if sqlite.IsConstraint(err) {
		return domain.LabResult{}, domain.ErrAlreadyExists
	}
	return result, err
}

func DigestReader(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", fmt.Errorf("digest evidence: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
