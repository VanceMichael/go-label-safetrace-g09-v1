package trace

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Consistency struct{ DB *sqlite.DB }

func NewConsistency(db *sqlite.DB) *Consistency { return &Consistency{DB: db} }
func (c *Consistency) CheckIncident(ctx context.Context, incidentID string) error {
	var status string
	if err := c.DB.QueryRowContext(ctx, `SELECT status FROM incidents WHERE id=?`, incidentID).Scan(&status); err != nil {
		return err
	}
	var open int
	if err := c.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM recall_targets rt JOIN recall_orders ro ON ro.id=rt.recall_id WHERE ro.incident_id=? AND rt.status NOT IN ('resolved','released')`, incidentID).Scan(&open); err != nil {
		return err
	}
	if status == string(domain.IncidentClosed) && open > 0 {
		return fmt.Errorf("%w: closed incident has %d open targets", domain.ErrConflict, open)
	}
	var invalid int
	if err := c.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM samples s JOIN lots l ON l.id=s.lot_id WHERE l.incident_id=? AND s.status='concluded' AND NOT EXISTS(SELECT 1 FROM lab_results lr WHERE lr.sample_id=s.id)`, incidentID).Scan(&invalid); err != nil {
		return err
	}
	if invalid > 0 {
		return fmt.Errorf("%w: concluded samples lack results", domain.ErrConflict)
	}
	return nil
}
func (c *Consistency) CheckLotGraph(ctx context.Context, incidentID string) (int, error) {
	rows, err := c.DB.QueryContext(ctx, `SELECT l.id FROM lots l WHERE l.incident_id=?`, incidentID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return count, err
		}
		var edges int
		if err := c.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM lot_links WHERE parent_lot_id=? OR child_lot_id=?`, id, id).Scan(&edges); err != nil {
			return count, err
		}
		count += edges
	}
	return count, rows.Err()
}

var _ = sql.ErrNoRows
var _ = sqlite.FormatTime
