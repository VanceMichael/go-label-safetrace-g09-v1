package trace

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Filter struct {
	Status, Origin, ExternalRef string
	OpenedAfter, OpenedBefore   time.Time
	Limit, Offset               int
}

func (r *Repository) Filter(ctx context.Context, incidentID string, filter Filter) (domain.Page[domain.Lot], error) {
	if filter.Limit <= 0 || filter.Limit > 100 {
		filter.Limit = 50
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	where := []string{"incident_id=?"}
	args := []any{incidentID}
	if filter.Status != "" {
		where = append(where, "status=?")
		args = append(args, filter.Status)
	}
	if filter.Origin != "" {
		where = append(where, "origin=?")
		args = append(args, filter.Origin)
	}
	if filter.ExternalRef != "" {
		where = append(where, "external_ref LIKE ?")
		args = append(args, "%"+filter.ExternalRef+"%")
	}
	if !filter.OpenedAfter.IsZero() {
		where = append(where, "created_at>=?")
		args = append(args, sqlite.FormatTime(filter.OpenedAfter))
	}
	if !filter.OpenedBefore.IsZero() {
		where = append(where, "created_at<?")
		args = append(args, sqlite.FormatTime(filter.OpenedBefore))
	}
	predicate := strings.Join(where, " AND ")
	var total int
	if err := r.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM lots WHERE "+predicate, args...).Scan(&total); err != nil {
		return domain.Page[domain.Lot]{}, err
	}
	query := fmt.Sprintf("SELECT id,incident_id,external_ref,origin,status,version,created_at FROM lots WHERE %s ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?", predicate)
	args = append(args, filter.Limit, filter.Offset)
	rows, err := r.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return domain.Page[domain.Lot]{}, err
	}
	defer rows.Close()
	page := domain.Page[domain.Lot]{Total: total, Limit: filter.Limit, Offset: filter.Offset}
	for rows.Next() {
		var lot domain.Lot
		var status, created string
		if err := rows.Scan(&lot.ID, &lot.IncidentID, &lot.ExternalRef, &lot.Origin, &status, &lot.Version, &created); err != nil {
			return page, err
		}
		lot.Status = domain.LotStatus(status)
		lot.CreatedAt = sqlite.TimeOrZero(created)
		page.Items = append(page.Items, lot)
	}
	return page, sqlite.RequireRows(rows)
}
func (r *Repository) WithTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
func (r *Repository) EnsureNoCycle(ctx context.Context, parent, child string) error {
	if parent == child {
		return domain.ErrConflict
	}
	var count int
	err := r.DB.QueryRowContext(ctx, `WITH RECURSIVE descendants(id) AS (SELECT child_lot_id FROM lot_links WHERE parent_lot_id=? UNION ALL SELECT ll.child_lot_id FROM lot_links ll JOIN descendants d ON d.id=ll.parent_lot_id) SELECT COUNT(*) FROM descendants WHERE id=?`, child, parent).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return domain.ErrConflict
	}
	return nil
}
