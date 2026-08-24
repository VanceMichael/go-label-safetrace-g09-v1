package recall

import (
	"context"
	"database/sql"
	"errors"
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

type TargetInput struct{ OrganizationID, LotID string }

func (s *Service) Create(ctx context.Context, incidentID, assessmentID, actorID, orgID, requestID string, targets []TargetInput) (domain.Recall, error) {
	now := s.Now().UTC()
	item := domain.Recall{ID: domain.NewID("rec"), IncidentID: incidentID, AssessmentID: assessmentID, Status: domain.RecallDraft, Version: 1, CreatedAt: now}
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var conclusion string
		if err := tx.QueryRowContext(ctx, `SELECT conclusion FROM risk_assessments WHERE id=? AND incident_id=?`, assessmentID, incidentID).Scan(&conclusion); errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		} else if err != nil {
			return err
		}
		if conclusion != "positive" && conclusion != "recall" {
			return domain.ErrInvalidState
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO recall_orders(id,incident_id,assessment_id,status,version,created_at) VALUES(?,?,?,?,?,?)`, item.ID, item.IncidentID, item.AssessmentID, item.Status, 1, sqlite.FormatTime(now)); err != nil {
			return err
		}
		for _, target := range targets {
			if target.OrganizationID == "" || target.LotID == "" {
				return domain.ErrValidation
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO recall_targets(id,recall_id,organization_id,lot_id,status,version) VALUES(?,?,?,?,?,?)`, domain.NewID("target"), item.ID, target.OrganizationID, target.LotID, domain.TargetPending, 1); err != nil {
				return err
			}
		}
		if err := s.Audit.Record(ctx, tx, orgID, actorID, "recall", item.ID, "create", "success", requestID, map[string]any{"targets": len(targets)}); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "recall", item.ID, "recall.created", item)
	})
	return item, err
}

func (s *Service) Publish(ctx context.Context, id, actorID, orgID, requestID string) (domain.Recall, error) {
	var item domain.Recall
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status, created, published sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT incident_id,assessment_id,status,version,created_at,published_at FROM recall_orders WHERE id=?`, id).Scan(&item.IncidentID, &item.AssessmentID, &status, &item.Version, &created, &published)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		item.ID = id
		item.Status = domain.RecallStatus(sqlite.StringOrEmpty(status))
		item.CreatedAt = sqlite.TimeOrZero(sqlite.StringOrEmpty(created))
		if !item.Status.CanMoveTo(domain.RecallPublished) {
			return domain.ErrInvalidState
		}
		now := s.Now().UTC()
		res, err := tx.ExecContext(ctx, `UPDATE recall_orders SET status='published',published_at=?,version=version+1 WHERE id=? AND version=?`, sqlite.FormatTime(now), id, item.Version)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		item.Status = domain.RecallPublished
		item.PublishedAt = now
		item.Version++
		if err := s.Audit.Record(ctx, tx, orgID, actorID, "recall", id, "publish", "success", requestID, item); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "recall", id, "recall.published", item)
	})
	return item, err
}

func (s *Service) ClaimTarget(ctx context.Context, id, owner, requestID string, lease time.Duration) (domain.RecallTarget, error) {
	var item domain.RecallTarget
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status, leaseUntil string
		err := tx.QueryRowContext(ctx, `SELECT recall_id,organization_id,lot_id,status,version,COALESCE(owner_id,''),COALESCE(lease_until,'') FROM recall_targets WHERE id=?`, id).Scan(&item.RecallID, &item.OrganizationID, &item.LotID, &status, &item.Version, &item.OwnerID, &leaseUntil)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		item.ID = id
		item.Status = domain.TargetStatus(status)
		item.LeaseUntil = sqlite.TimeOrZero(leaseUntil)
		if item.Status != domain.TargetPending {
			return domain.ErrInvalidState
		}
		now := s.Now().UTC()
		item.Status = domain.TargetClaimed
		item.OwnerID = owner
		item.LeaseUntil = now.Add(lease)
		res, err := tx.ExecContext(ctx, `UPDATE recall_targets SET status='claimed',owner_id=?,lease_until=?,version=version+1 WHERE id=? AND status='pending'`, owner, sqlite.FormatTime(item.LeaseUntil), id)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		var org string
		if err := tx.QueryRowContext(ctx, `SELECT organization_id FROM incidents i JOIN recall_orders r ON r.incident_id=i.id WHERE r.id=?`, item.RecallID).Scan(&org); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, tx, org, owner, "recall_target", id, "claim", "success", requestID, item); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "recall_target", id, "recall.target_claimed", item)
	})
	return item, err
}

func (s *Service) Resolve(ctx context.Context, id, owner, actorID, orgID, requestID string, action, proofURI, proofDigest string) (domain.Disposition, error) {
	if action == "" || proofURI == "" || proofDigest == "" {
		return domain.Disposition{}, domain.ErrValidation
	}
	now := s.Now().UTC()
	item := domain.Disposition{ID: domain.NewID("disp"), RecallTargetID: id, Action: action, ProofURI: proofURI, ProofDigest: proofDigest, RecordedBy: actorID, RecordedAt: now}
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status string
		var version int
		if err := tx.QueryRowContext(ctx, `SELECT status,version FROM recall_targets WHERE id=? AND owner_id=?`, id, owner).Scan(&status, &version); errors.Is(err, sql.ErrNoRows) {
			return domain.ErrLeaseLost
		} else if err != nil {
			return err
		}
		if status != string(domain.TargetClaimed) {
			return domain.ErrInvalidState
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO disposition_records(id,recall_target_id,action,proof_uri,proof_digest,recorded_by,recorded_at) VALUES(?,?,?,?,?,?,?)`, item.ID, id, action, proofURI, proofDigest, actorID, sqlite.FormatTime(now)); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE recall_targets SET status='resolved',owner_id=NULL,lease_until=NULL,resolved_at=?,version=version+1 WHERE id=? AND version=? AND owner_id=?`, sqlite.FormatTime(now), id, version, owner)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrLeaseLost
		}
		if err := s.Audit.Record(ctx, tx, orgID, actorID, "recall_target", id, "resolve", "success", requestID, item); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "recall_target", id, "recall.target_resolved", item)
	})
	return item, err
}

func (s *Service) Close(ctx context.Context, id, actorID, orgID, requestID string) error {
	return s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status string
		var version int
		if err := tx.QueryRowContext(ctx, `SELECT status,version FROM recall_orders WHERE id=?`, id).Scan(&status, &version); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return domain.ErrNotFound
			}
			return err
		}
		if domain.RecallStatus(status) != domain.RecallPublished && domain.RecallStatus(status) != domain.RecallResolving {
			return domain.ErrInvalidState
		}
		var open int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM recall_targets WHERE recall_id=? AND status NOT IN ('resolved','released')`, id).Scan(&open); err != nil {
			return err
		}
		if open != 0 {
			return domain.ErrConflict
		}
		res, err := tx.ExecContext(ctx, `UPDATE recall_orders SET status='closed',closed_at=?,version=version+1 WHERE id=? AND version=?`, sqlite.FormatTime(s.Now().UTC()), id, version)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		if err := s.Audit.Record(ctx, tx, orgID, actorID, "recall", id, "close", "success", requestID, map[string]int{"open_targets": open}); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "recall", id, "recall.closed", map[string]string{"id": id})
	})
}
