package incident

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Repository struct{ DB *sqlite.DB }

func NewRepository(db *sqlite.DB) *Repository { return &Repository{DB: db} }

func (r *Repository) List(ctx context.Context, organizationID string, limit, offset int) (domain.Page[domain.Incident], error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM incidents WHERE organization_id=?`, organizationID).Scan(&total); err != nil {
		return domain.Page[domain.Incident]{}, err
	}
	rows, err := r.DB.QueryContext(ctx, `SELECT id,organization_id,title,status,severity,version,opened_at,closed_at FROM incidents WHERE organization_id=? ORDER BY opened_at DESC,id DESC LIMIT ? OFFSET ?`, organizationID, limit, offset)
	if err != nil {
		return domain.Page[domain.Incident]{}, err
	}
	defer rows.Close()
	page := domain.Page[domain.Incident]{Limit: limit, Offset: offset, Total: total}
	for rows.Next() {
		item, err := scanIncidentRows(rows)
		if err != nil {
			return domain.Page[domain.Incident]{}, err
		}
		page.Items = append(page.Items, item)
	}
	return page, sqlite.RequireRows(rows)
}
func scanIncidentRows(row *sql.Rows) (domain.Incident, error) {
	var item domain.Incident
	var status, opened string
	var closed sql.NullString
	err := row.Scan(&item.ID, &item.OrganizationID, &item.Title, &status, &item.Severity, &item.Version, &opened, &closed)
	item.Status = domain.IncidentStatus(status)
	item.OpenedAt = sqlite.TimeOrZero(opened)
	item.ClosedAt = sqlite.TimeOrZero(sqlite.StringOrEmpty(closed))
	return item, err
}
func (r *Repository) CountOpenTargets(ctx context.Context, incidentID string) (int, error) {
	var count int
	err := r.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM recall_targets rt JOIN recall_orders ro ON ro.id=rt.recall_id WHERE ro.incident_id=? AND rt.status NOT IN ('resolved','released')`, incidentID).Scan(&count)
	return count, err
}
func (r *Repository) EnsureIncident(ctx context.Context, id string) error {
	var value string
	err := r.DB.QueryRowContext(ctx, `SELECT id FROM incidents WHERE id=?`, id).Scan(&value)
	if err == sql.ErrNoRows {
		return domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("ensure incident: %w", err)
	}
	return nil
}
