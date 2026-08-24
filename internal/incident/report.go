package incident

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
)

type Report struct {
	IncidentID, Title, Status, Severity                   string
	LotCount, SampleCount, PositiveCount, OpenTargetCount int
	Sources                                               []string
}

func (s *Service) BuildReport(ctx context.Context, id string) (Report, error) {
	var report Report
	err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		var org string
		var opened string
		var closed sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT organization_id,title,status,severity,opened_at,closed_at FROM incidents WHERE id=?`, id).Scan(&org, &report.Title, &report.Status, &report.Severity, &opened, &closed)
		if err != nil {
			return err
		}
		report.IncidentID = id
		queries := []struct {
			dst   *int
			query string
		}{{&report.LotCount, `SELECT COUNT(*) FROM lots WHERE incident_id=?`}, {&report.SampleCount, `SELECT COUNT(*) FROM samples s JOIN lots l ON l.id=s.lot_id WHERE l.incident_id=?`}, {&report.PositiveCount, `SELECT COUNT(*) FROM lab_results lr JOIN samples s ON s.id=lr.sample_id JOIN lots l ON l.id=s.lot_id WHERE l.incident_id=? AND lr.conclusion='positive'`}, {&report.OpenTargetCount, `SELECT COUNT(*) FROM recall_targets t JOIN recall_orders r ON r.id=t.recall_id WHERE r.incident_id=? AND t.status NOT IN ('resolved','released')`}}
		for _, item := range queries {
			if err := tx.QueryRowContext(ctx, item.query, id).Scan(item.dst); err != nil {
				return err
			}
		}
		rows, err := tx.QueryContext(ctx, `SELECT DISTINCT origin FROM lots WHERE incident_id=? ORDER BY origin`, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var source string
			if err := rows.Scan(&source); err != nil {
				return err
			}
			if source = strings.TrimSpace(source); source != "" {
				report.Sources = append(report.Sources, source)
			}
		}
		return rows.Err()
	})
	if err != nil {
		return Report{}, fmt.Errorf("build incident report: %w", err)
	}
	return report, nil
}
func (s *Service) CanClose(ctx context.Context, id string) error {
	report, err := s.BuildReport(ctx, id)
	if err != nil {
		return err
	}
	if report.Status != "contained" || report.OpenTargetCount > 0 {
		return domain.ErrConflict
	}
	return nil
}
