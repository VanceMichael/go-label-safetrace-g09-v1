package recall

import (
	"context"
	"database/sql"
	"errors"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Repository struct{ DB *sqlite.DB }

func NewRepository(db *sqlite.DB) *Repository { return &Repository{DB: db} }
func (r *Repository) PendingTargets(ctx context.Context, recallID string) ([]domain.RecallTarget, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT id,recall_id,organization_id,lot_id,status,COALESCE(owner_id,''),COALESCE(lease_until,''),version,COALESCE(notified_at,''),COALESCE(resolved_at,'') FROM recall_targets WHERE recall_id=? ORDER BY id`, recallID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []domain.RecallTarget
	for rows.Next() {
		var item domain.RecallTarget
		var status, lease, notified, resolved string
		if err := rows.Scan(&item.ID, &item.RecallID, &item.OrganizationID, &item.LotID, &status, &item.OwnerID, &lease, &item.Version, &notified, &resolved); err != nil {
			return nil, err
		}
		item.Status = domain.TargetStatus(status)
		item.LeaseUntil = sqlite.TimeOrZero(lease)
		item.NotifiedAt = sqlite.TimeOrZero(notified)
		item.ResolvedAt = sqlite.TimeOrZero(resolved)
		result = append(result, item)
	}
	return result, sqlite.RequireRows(rows)
}
func (r *Repository) Get(ctx context.Context, id string) (domain.RecallTarget, error) {
	var item domain.RecallTarget
	var status, lease, notified, resolved string
	err := r.DB.QueryRowContext(ctx, `SELECT id,recall_id,organization_id,lot_id,status,COALESCE(owner_id,''),COALESCE(lease_until,''),version,COALESCE(notified_at,''),COALESCE(resolved_at,'') FROM recall_targets WHERE id=?`, id).Scan(&item.ID, &item.RecallID, &item.OrganizationID, &item.LotID, &status, &item.OwnerID, &lease, &item.Version, &notified, &resolved)
	item.Status = domain.TargetStatus(status)
	item.LeaseUntil = sqlite.TimeOrZero(lease)
	item.NotifiedAt = sqlite.TimeOrZero(notified)
	item.ResolvedAt = sqlite.TimeOrZero(resolved)
	if errors.Is(err, sql.ErrNoRows) {
		return item, domain.ErrNotFound
	}
	return item, err
}
