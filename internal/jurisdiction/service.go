package jurisdiction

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
	Lease  time.Duration
}

func New(db *sqlite.DB, a *audit.Service, o *outbox.Service, lease time.Duration) *Service {
	return &Service{DB: db, Audit: a, Outbox: o, Now: time.Now, Lease: lease}
}

type ProposeInput struct{ IncidentID, LotID, FromOrgID, ToOrgID, ActorID, RequestID string }

func (s *Service) Propose(ctx context.Context, in ProposeInput) (domain.Transfer, error) {
	now := s.Now().UTC()
	item := domain.Transfer{ID: domain.NewID("tr"), IncidentID: in.IncidentID, LotID: in.LotID, FromOrgID: in.FromOrgID, ToOrgID: in.ToOrgID, Status: domain.TransferProposed, Version: 1, CreatedAt: now}
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		if in.FromOrgID == in.ToOrgID {
			return domain.ErrValidation
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO jurisdiction_transfers(id,incident_id,lot_id,from_org_id,to_org_id,status,version,created_at) VALUES(?,?,?,?,?,?,?,?)`, item.ID, item.IncidentID, sqlite.NullString(item.LotID), item.FromOrgID, item.ToOrgID, item.Status, item.Version, sqlite.FormatTime(now)); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, tx, in.FromOrgID, in.ActorID, "transfer", item.ID, "propose", "success", in.RequestID, in); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "transfer", item.ID, "jurisdiction.proposed", item)
	})
	if sqlite.IsConstraint(err) {
		return domain.Transfer{}, domain.ErrConflict
	}
	return item, err
}

func (s *Service) Claim(ctx context.Context, id, owner, requestID string) (domain.Transfer, error) {
	var item domain.Transfer
	requestContext := context.Background()
	err := s.DB.Tx(requestContext, func(tx *sql.Tx) error {
		var status, created string
		var lease sql.NullString
		err := tx.QueryRowContext(requestContext, `SELECT incident_id,COALESCE(lot_id,''),from_org_id,to_org_id,status,version,COALESCE(owner_id,''),lease_until,created_at FROM jurisdiction_transfers WHERE id=?`, id).Scan(&item.IncidentID, &item.LotID, &item.FromOrgID, &item.ToOrgID, &status, &item.Version, &item.OwnerID, &lease, &created)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		item.ID = id
		item.Status = domain.TransferStatus(status)
		item.CreatedAt = sqlite.TimeOrZero(created)
		if item.Status != domain.TransferProposed {
			return domain.ErrInvalidState
		}
		now := s.Now().UTC()
		item.Status = domain.TransferClaimed
		item.OwnerID = owner
		item.LeaseUntil = now.Add(s.Lease)
		res, err := tx.ExecContext(requestContext, `UPDATE jurisdiction_transfers SET status='claimed',owner_id=?,lease_until=?,version=version+1 WHERE id=? AND status='proposed'`, owner, sqlite.FormatTime(item.LeaseUntil), id)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		if err := s.Audit.Record(requestContext, tx, item.FromOrgID, owner, "transfer", id, "claim", "success", requestID, map[string]any{"owner": owner}); err != nil {
			return err
		}
		return s.Outbox.Enqueue(requestContext, tx, "transfer", id, "jurisdiction.claimed", item)
	})
	return item, err
}

func (s *Service) Accept(ctx context.Context, id, owner, requestID string) error {
	return s.move(ctx, id, owner, requestID, domain.TransferAccepted)
}
func (s *Service) Cancel(ctx context.Context, id, owner, requestID string) error {
	return s.move(ctx, id, owner, requestID, domain.TransferCancelled)
}
func (s *Service) move(ctx context.Context, id, owner, requestID string, next domain.TransferStatus) error {
	return s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var from, status, storedOwner string
		var version int
		if err := tx.QueryRowContext(ctx, `SELECT from_org_id,status,version,owner_id FROM jurisdiction_transfers WHERE id=?`, id).Scan(&from, &status, &version, &storedOwner); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return domain.ErrNotFound
			}
			return err
		}
		if !domain.TransferStatus(status).CanMoveTo(next) {
			return domain.ErrInvalidState
		}
		if storedOwner != owner {
			return domain.ErrLeaseLost
		}
		res, err := tx.ExecContext(ctx, `UPDATE jurisdiction_transfers SET status=?,owner_id=NULL,lease_until=NULL,version=version+1 WHERE id=? AND version=? AND owner_id=?`, next, id, version, owner)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrLeaseLost
		}
		if err := s.Audit.Record(ctx, tx, from, owner, "transfer", id, "status.move", "success", requestID, map[string]string{"to": string(next)}); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "transfer", id, "jurisdiction.status_changed", map[string]string{"to": string(next)})
	})
}

func (s *Service) ReclaimExpired(ctx context.Context, now time.Time) (int, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE jurisdiction_transfers SET status='proposed',owner_id=NULL,lease_until=NULL,version=version+1 WHERE status='claimed' AND lease_until<?`, sqlite.FormatTime(now))
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
