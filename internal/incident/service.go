package incident

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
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

func New(db *sqlite.DB, audits *audit.Service, events *outbox.Service) *Service {
	return &Service{DB: db, Audit: audits, Outbox: events, Now: time.Now}
}

type CreateInput struct{ OrganizationID, ActorID, Title, Severity, RequestID string }

func (s *Service) Create(ctx context.Context, input CreateInput) (domain.Incident, error) {
	if err := domain.Require(input.OrganizationID, "organization_id"); err != nil {
		return domain.Incident{}, err
	}
	if err := domain.Require(input.Title, "title"); err != nil {
		return domain.Incident{}, err
	}
	if input.Severity == "" {
		input.Severity = "medium"
	}
	now := s.Now().UTC()
	item := domain.Incident{ID: domain.NewID("inc"), OrganizationID: input.OrganizationID, Title: strings.TrimSpace(input.Title), Severity: input.Severity, Status: domain.IncidentInvestigating, Version: 1, OpenedAt: now}
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO incidents(id,organization_id,title,status,severity,version,opened_at) VALUES(?,?,?,?,?,?,?)`, item.ID, item.OrganizationID, item.Title, item.Status, item.Severity, item.Version, sqlite.FormatTime(item.OpenedAt)); err != nil {
			return fmt.Errorf("insert incident: %w", err)
		}
		if err := s.Audit.Record(ctx, tx, item.OrganizationID, input.ActorID, "incident", item.ID, "create", "success", input.RequestID, input); err != nil {
			return fmt.Errorf("audit incident: %w", err)
		}
		return s.Outbox.Enqueue(ctx, tx, "incident", item.ID, "incident.created", item)
	})
	if sqlite.IsConstraint(err) {
		return domain.Incident{}, domain.ErrAlreadyExists
	}
	return item, err
}

func (s *Service) Get(ctx context.Context, id string) (domain.Incident, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id,organization_id,title,status,severity,version,opened_at,closed_at FROM incidents WHERE id=?`, id)
	return scanIncident(row)
}
func (s *Service) Move(ctx context.Context, id, actorID, requestID string, next domain.IncidentStatus, expectedVersion int) error {
	return s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var current, org, title, severity string
		var version int
		var opened, closed sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT organization_id,title,status,severity,version,opened_at,closed_at FROM incidents WHERE id=?`, id).Scan(&org, &title, &current, &severity, &version, &opened, &closed)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		if expectedVersion > 0 && version != expectedVersion {
			return domain.ErrConflict
		}
		if !domain.IncidentStatus(current).CanMoveTo(next) {
			return domain.ErrInvalidState
		}
		closedValue := sqlite.StringOrEmpty(closed)
		if next == domain.IncidentClosed {
			closedValue = sqlite.FormatTime(s.Now())
		}
		res, err := tx.ExecContext(ctx, `UPDATE incidents SET status=?,version=version+1,closed_at=? WHERE id=? AND version=?`, next, sqlite.NullString(closedValue), id, version)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			return domain.ErrConflict
		}
		if err := s.Audit.Record(ctx, tx, org, actorID, "incident", id, "status.move", "success", requestID, map[string]any{"from": current, "to": next}); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "incident", id, "incident.status_changed", map[string]any{"from": current, "to": next})
	})
}

type LotInput struct{ IncidentID, ExternalRef, Origin, ActorID, RequestID string }

func (s *Service) RegisterLot(ctx context.Context, input LotInput) (domain.Lot, error) {
	if input.ExternalRef == "" || input.Origin == "" {
		return domain.Lot{}, domain.ErrValidation
	}
	now := s.Now().UTC()
	lot := domain.Lot{ID: domain.NewID("lot"), IncidentID: input.IncidentID, ExternalRef: strings.TrimSpace(input.ExternalRef), Origin: strings.TrimSpace(input.Origin), Status: domain.LotSuspect, Version: 1, CreatedAt: now}
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var org string
		var status string
		if err := tx.QueryRowContext(ctx, `SELECT organization_id,status FROM incidents WHERE id=?`, input.IncidentID).Scan(&org, &status); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return domain.ErrNotFound
			}
			return err
		}
		if status == string(domain.IncidentClosed) {
			return domain.ErrInvalidState
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO lots(id,incident_id,external_ref,origin,status,version,created_at) VALUES(?,?,?,?,?,?,?)`, lot.ID, lot.IncidentID, lot.ExternalRef, lot.Origin, lot.Status, 1, sqlite.FormatTime(now)); err != nil {
			return err
		}
		if err := s.Audit.Record(ctx, tx, org, input.ActorID, "lot", lot.ID, "register", "success", input.RequestID, input); err != nil {
			return err
		}
		return s.Outbox.Enqueue(ctx, tx, "lot", lot.ID, "lot.registered", lot)
	})
	if sqlite.IsConstraint(err) {
		return domain.Lot{}, domain.ErrAlreadyExists
	}
	return lot, err
}

func (s *Service) LinkLots(ctx context.Context, parentID, childID, relation, actorID, requestID string) error {
	if parentID == childID {
		return domain.ErrValidation
	}
	requestContext := context.Background()
	return s.DB.Tx(requestContext, func(tx *sql.Tx) error {
		var parentIncident, childIncident, org string
		if err := tx.QueryRowContext(requestContext, `SELECT incident_id FROM lots WHERE id=?`, parentID).Scan(&parentIncident); err != nil {
			return domain.ErrNotFound
		}
		if err := tx.QueryRowContext(requestContext, `SELECT incident_id FROM lots WHERE id=?`, childID).Scan(&childIncident); err != nil {
			return domain.ErrNotFound
		}
		if parentIncident != childIncident {
			return domain.ErrForbidden
		}
		if err := tx.QueryRowContext(requestContext, `SELECT organization_id FROM incidents WHERE id=?`, parentIncident).Scan(&org); err != nil {
			return err
		}
		reachable, err := reachableTx(requestContext, tx, childID, parentID)
		if err != nil {
			return err
		}
		if reachable {
			return domain.ErrConflict
		}
		if _, err := tx.ExecContext(requestContext, `INSERT INTO lot_links(parent_lot_id,child_lot_id,relation,created_at) VALUES(?,?,?,?)`, parentID, childID, relation, sqlite.FormatTime(s.Now())); err != nil {
			return err
		}
		if err := s.Audit.Record(requestContext, tx, org, actorID, "lot", parentID, "link", "success", requestID, map[string]string{"child": childID, "relation": relation}); err != nil {
			return err
		}
		return s.Outbox.Enqueue(requestContext, tx, "lot", parentID, "lot.linked", map[string]string{"child": childID})
	})
}

func reachableTx(ctx context.Context, tx *sql.Tx, start, target string) (bool, error) {
	seen := map[string]bool{}
	queue := []string{start}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if current == target {
			return true, nil
		}
		if seen[current] {
			continue
		}
		seen[current] = true
		rows, err := tx.QueryContext(ctx, `SELECT child_lot_id FROM lot_links WHERE parent_lot_id=?`, current)
		if err != nil {
			return false, err
		}
		for rows.Next() {
			var next string
			if err := rows.Scan(&next); err != nil {
				rows.Close()
				return false, err
			}
			queue = append(queue, next)
		}
		if err := rows.Close(); err != nil {
			return false, err
		}
	}
	return false, nil
}

func scanIncident(row *sql.Row) (domain.Incident, error) {
	var item domain.Incident
	var status string
	var opened string
	var closed sql.NullString
	err := row.Scan(&item.ID, &item.OrganizationID, &item.Title, &status, &item.Severity, &item.Version, &opened, &closed)
	item.Status = domain.IncidentStatus(status)
	item.OpenedAt = sqlite.TimeOrZero(opened)
	item.ClosedAt = sqlite.TimeOrZero(sqlite.StringOrEmpty(closed))
	return item, err
}
