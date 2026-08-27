package trace

import (
	"context"
	"database/sql"
	"strings"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Repository struct{ DB *sqlite.DB }

func NewRepository(db *sqlite.DB) *Repository { return &Repository{DB: db} }
func (r *Repository) Search(ctx context.Context, incidentID, status string, limit, offset int) (domain.Page[domain.Lot], error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	where := `incident_id=?`
	args := []any{incidentID}
	if status != "" {
		where += " AND status=?"
		args = append(args, status)
	}
	var total int
	if err := r.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM lots WHERE "+where, args...).Scan(&total); err != nil {
		return domain.Page[domain.Lot]{}, err
	}
	args = append(args, limit, offset)
	rows, err := r.DB.QueryContext(ctx, "SELECT id,incident_id,external_ref,origin,status,version,created_at FROM lots WHERE "+where+" ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?", args...)
	if err != nil {
		return domain.Page[domain.Lot]{}, err
	}
	defer rows.Close()
	page := domain.Page[domain.Lot]{Total: total, Limit: limit, Offset: offset}
	for rows.Next() {
		var lot domain.Lot
		var statusText, created string
		if err := rows.Scan(&lot.ID, &lot.IncidentID, &lot.ExternalRef, &lot.Origin, &statusText, &lot.Version, &created); err != nil {
			return page, err
		}
		lot.Status = domain.LotStatus(strings.TrimSpace(statusText))
		lot.CreatedAt = sqlite.TimeOrZero(created)
		page.Items = append(page.Items, lot)
	}
	return page, sqlite.RequireRows(rows)
}
func (r *Repository) Exists(ctx context.Context, id string) bool {
	var value string
	return r.DB.QueryRowContext(ctx, `SELECT id FROM lots WHERE id=?`, id).Scan(&value) == nil
}
func (r *Repository) ScanRows(rows *sql.Rows) error { return sqlite.RequireRows(rows) }
