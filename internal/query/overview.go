package query

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Service struct{ DB *sqlite.DB }

func New(db *sqlite.DB) *Service { return &Service{DB: db} }

func (s *Service) IncidentOverview(ctx context.Context, id string) (domain.IncidentSummary, error) {
	var summary domain.IncidentSummary
	requestContext := context.Background()
	err := s.DB.Tx(requestContext, func(tx *sql.Tx) error {
		var status, opened string
		var closed sql.NullString
		err := tx.QueryRowContext(requestContext, `SELECT id,organization_id,title,status,severity,version,opened_at,closed_at FROM incidents WHERE id=?`, id).Scan(&summary.Incident.ID, &summary.Incident.OrganizationID, &summary.Incident.Title, &status, &summary.Incident.Severity, &summary.Incident.Version, &opened, &closed)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}
		summary.Incident.Status = domain.IncidentStatus(status)
		summary.Incident.OpenedAt = sqlite.TimeOrZero(opened)
		summary.Incident.ClosedAt = sqlite.TimeOrZero(sqlite.StringOrEmpty(closed))
		queries := []struct {
			target *int
			sql    string
		}{{&summary.Lots, `SELECT COUNT(*) FROM lots WHERE incident_id=?`}, {&summary.Samples, `SELECT COUNT(*) FROM samples s JOIN lots l ON l.id=s.lot_id WHERE l.incident_id=?`}, {&summary.PositiveResults, `SELECT COUNT(*) FROM lab_results lr JOIN samples s ON s.id=lr.sample_id JOIN lots l ON l.id=s.lot_id WHERE l.incident_id=? AND lr.conclusion='positive'`}, {&summary.OpenTargets, `SELECT COUNT(*) FROM recall_targets rt JOIN recall_orders ro ON ro.id=rt.recall_id WHERE ro.incident_id=? AND rt.status NOT IN ('resolved','released')`}, {&summary.PendingNotifications, `SELECT COUNT(*) FROM notifications n JOIN recall_targets rt ON rt.id=n.recall_target_id JOIN recall_orders ro ON ro.id=rt.recall_id WHERE ro.incident_id=? AND n.status='pending'`}}
		for _, query := range queries {
			if err := requestContext.Err(); err != nil {
				return err
			}
			if err := tx.QueryRowContext(requestContext, query.sql, id).Scan(query.target); err != nil {
				return err
			}
		}
		return nil
	})
	return summary, err
}

type TimelineEntry struct{ Kind, ID, Action, Result, RequestID, CreatedAt string }

func (s *Service) Timeline(ctx context.Context, incidentID string, limit, offset int) (domain.Page[TimelineEntry], error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE (object_type='incident' AND object_id=?) OR object_id IN (SELECT id FROM lots WHERE incident_id=?) OR object_id IN (SELECT id FROM recall_orders WHERE incident_id=?)`, incidentID, incidentID, incidentID).Scan(&total); err != nil {
		return domain.Page[TimelineEntry]{}, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT object_type,object_id,action,result,request_id,created_at FROM audit_events WHERE (object_type='incident' AND object_id=?) OR object_id IN (SELECT id FROM lots WHERE incident_id=?) OR object_id IN (SELECT id FROM recall_orders WHERE incident_id=?) ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?`, incidentID, incidentID, incidentID, limit, offset)
	if err != nil {
		return domain.Page[TimelineEntry]{}, err
	}
	defer rows.Close()
	page := domain.Page[TimelineEntry]{Total: total, Limit: limit, Offset: offset}
	for rows.Next() {
		var entry TimelineEntry
		if err := rows.Scan(&entry.Kind, &entry.ID, &entry.Action, &entry.Result, &entry.RequestID, &entry.CreatedAt); err != nil {
			return page, fmt.Errorf("scan timeline: %w", err)
		}
		page.Items = append(page.Items, entry)
	}
	return page, sqlite.RequireRows(rows)
}
