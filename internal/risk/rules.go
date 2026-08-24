package risk

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

type Rule struct {
	Name      string
	Analyte   string
	Threshold float64
	Unit      string
}
type RuleSet struct{ Rules []Rule }

func (r RuleSet) Evaluate(analyte string, value float64, unit string) string {
	for _, rule := range r.Rules {
		if strings.EqualFold(rule.Analyte, analyte) && strings.EqualFold(rule.Unit, unit) {
			if value >= rule.Threshold {
				return "positive"
			}
			return "negative"
		}
	}
	return "unknown"
}
func (r RuleSet) Validate() error {
	seen := map[string]bool{}
	for _, rule := range r.Rules {
		if rule.Name == "" || rule.Analyte == "" || rule.Unit == "" || rule.Threshold < 0 {
			return fmt.Errorf("invalid risk rule")
		}
		key := strings.ToLower(rule.Analyte + "/" + rule.Unit)
		if seen[key] {
			return fmt.Errorf("duplicate rule %s", key)
		}
		seen[key] = true
	}
	return nil
}

type EvidenceSummary struct{ Samples, Concluded, Positive int }

func LoadEvidence(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, incidentID string) (EvidenceSummary, error) {
	var summary EvidenceSummary
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM samples s JOIN lots l ON l.id=s.lot_id WHERE l.incident_id=?`, incidentID).Scan(&summary.Samples); err != nil {
		return summary, err
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM samples s JOIN lots l ON l.id=s.lot_id WHERE l.incident_id=? AND s.status='concluded'`, incidentID).Scan(&summary.Concluded); err != nil {
		return summary, err
	}
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM lab_results lr JOIN samples s ON s.id=lr.sample_id JOIN lots l ON l.id=s.lot_id WHERE l.incident_id=? AND lr.conclusion='positive'`, incidentID).Scan(&summary.Positive)
	return summary, err
}
