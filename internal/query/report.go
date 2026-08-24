package query

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
)

type RiskRow struct {
	IncidentID, Title, Severity, Conclusion string
	PositiveSamples, OpenTargets            int
}

func (s *Service) RiskQueue(ctx context.Context, organizationID, conclusion string, limit, offset int) (domain.Page[RiskRow], error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	pred := []string{"i.organization_id=?"}
	args := []any{organizationID}
	if conclusion != "" {
		pred = append(pred, "COALESCE(ra.conclusion,'')=?")
		args = append(args, conclusion)
	}
	where := strings.Join(pred, " AND ")
	var total int
	if err := s.DB.QueryRowContext(ctx, "SELECT COUNT(DISTINCT i.id) FROM incidents i LEFT JOIN risk_assessments ra ON ra.incident_id=i.id AND ra.version=(SELECT MAX(version) FROM risk_assessments WHERE incident_id=i.id) WHERE "+where, args...).Scan(&total); err != nil {
		return domain.Page[RiskRow]{}, err
	}
	query := fmt.Sprintf(`SELECT i.id,i.title,i.severity,COALESCE(ra.conclusion,''),COALESCE((SELECT COUNT(*) FROM lab_results lr JOIN samples sm ON sm.id=lr.sample_id JOIN lots lo ON lo.id=sm.lot_id WHERE lo.incident_id=i.id AND lr.conclusion='positive'),0),COALESCE((SELECT COUNT(*) FROM recall_targets rt JOIN recall_orders ro ON ro.id=rt.recall_id WHERE ro.incident_id=i.id AND rt.status NOT IN ('resolved','released')),0) FROM incidents i LEFT JOIN risk_assessments ra ON ra.incident_id=i.id AND ra.version=(SELECT MAX(version) FROM risk_assessments WHERE incident_id=i.id) WHERE %s ORDER BY i.opened_at DESC,i.id DESC LIMIT ? OFFSET ?`, where)
	args = append(args, limit, offset)
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return domain.Page[RiskRow]{}, err
	}
	defer rows.Close()
	page := domain.Page[RiskRow]{Total: total, Limit: limit, Offset: offset}
	for rows.Next() {
		var row RiskRow
		if err := rows.Scan(&row.IncidentID, &row.Title, &row.Severity, &row.Conclusion, &row.PositiveSamples, &row.OpenTargets); err != nil {
			return page, err
		}
		page.Items = append(page.Items, row)
	}
	return page, rows.Err()
}
func (s *Service) CountByStatus(ctx context.Context, organizationID string) (map[string]int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT status,COUNT(*) FROM incidents WHERE organization_id=? GROUP BY status`, organizationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]int{}
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, err
		}
		result[status] = count
	}
	return result, rows.Err()
}

var _ = sql.ErrNoRows
