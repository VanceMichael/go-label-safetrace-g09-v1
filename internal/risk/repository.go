package risk

import (
	"context"
	"database/sql"
	"errors"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Repository struct{ DB *sqlite.DB }

func NewRepository(db *sqlite.DB) *Repository { return &Repository{DB: db} }
func (r *Repository) History(ctx context.Context, incidentID string) ([]domain.RiskAssessment, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT id,incident_id,version,conclusion,rationale,published_by,published_at FROM risk_assessments WHERE incident_id=? ORDER BY version`, incidentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []domain.RiskAssessment
	for rows.Next() {
		var item domain.RiskAssessment
		var published string
		if err := rows.Scan(&item.ID, &item.IncidentID, &item.Version, &item.Conclusion, &item.Rationale, &item.PublishedBy, &published); err != nil {
			return nil, err
		}
		item.PublishedAt = sqlite.TimeOrZero(published)
		result = append(result, item)
	}
	if err := sqlite.RequireRows(rows); err != nil {
		return nil, err
	}
	if len(result) == 0 {
		return nil, domain.ErrNotFound
	}
	return result, nil
}
func (r *Repository) Get(ctx context.Context, id string) (domain.RiskAssessment, error) {
	var item domain.RiskAssessment
	var published string
	err := r.DB.QueryRowContext(ctx, `SELECT id,incident_id,version,conclusion,rationale,published_by,published_at FROM risk_assessments WHERE id=?`, id).Scan(&item.ID, &item.IncidentID, &item.Version, &item.Conclusion, &item.Rationale, &item.PublishedBy, &published)
	item.PublishedAt = sqlite.TimeOrZero(published)
	if errors.Is(err, sql.ErrNoRows) {
		return item, domain.ErrNotFound
	}
	return item, err
}
