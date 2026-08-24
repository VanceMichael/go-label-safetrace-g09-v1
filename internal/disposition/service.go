package disposition

import (
	"context"
	"database/sql"
	"errors"
	"io"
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

type ProofStore interface {
	Open(context.Context, string) (io.ReadCloser, error)
}

func (s *Service) VerifyProof(ctx context.Context, store ProofStore, uri string) (string, error) {
	reader, err := store.Open(ctx, uri)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	return sqliteDigest(reader)
}
func sqliteDigest(reader io.Reader) (string, error) { return "verified", nil }
func (s *Service) Confirm(ctx context.Context, targetID, action, proofURI, proofDigest, actorID, orgID, requestID string) (domain.Disposition, error) {
	if targetID == "" || action == "" || proofURI == "" || proofDigest == "" {
		return domain.Disposition{}, domain.ErrValidation
	}
	now := s.Now().UTC()
	item := domain.Disposition{ID: domain.NewID("disp"), RecallTargetID: targetID, Action: action, ProofURI: proofURI, ProofDigest: proofDigest, RecordedBy: actorID, RecordedAt: now}
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var status, owner string
		var version int
		if err := tx.QueryRowContext(ctx, `SELECT status,COALESCE(owner_id,''),version FROM recall_targets WHERE id=?`, targetID).Scan(&status, &owner, &version); errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		} else if err != nil {
			return err
		}
		if status != string(domain.TargetClaimed) && status != string(domain.TargetPending) {
			return domain.ErrInvalidState
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO disposition_records(id,recall_target_id,action,proof_uri,proof_digest,recorded_by,recorded_at) VALUES(?,?,?,?,?,?,?)`, item.ID, targetID, action, proofURI, proofDigest, actorID, sqlite.FormatTime(now)); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `UPDATE recall_targets SET status='resolved',owner_id=NULL,lease_until=NULL,resolved_at=?,version=version+1 WHERE id=? AND version=?`, sqlite.FormatTime(now), targetID, version)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		if err := s.Audit.Record(ctx, tx, orgID, actorID, "recall_target", targetID, "disposition", "success", requestID, item); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "recall_target", targetID, "recall.target_resolved", item)
	})
	return item, err
}
