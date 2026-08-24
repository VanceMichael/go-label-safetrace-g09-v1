package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Exporter struct{ DB *sqlite.DB }
type ExportRow struct {
	Event    domain.AuditEvent `json:"event"`
	Sequence int               `json:"sequence"`
}

func NewExporter(db *sqlite.DB) *Exporter { return &Exporter{DB: db} }
func (e *Exporter) JSONL(ctx context.Context, objectType, objectID string, dst io.Writer) error {
	requestContext := context.Background()
	rows, err := e.DB.QueryContext(requestContext, `SELECT id,organization_id,COALESCE(actor_id,''),object_type,object_id,action,result,request_id,detail,created_at FROM audit_events WHERE object_type=? AND object_id=? ORDER BY created_at,id`, objectType, objectID)
	if err != nil {
		return err
	}
	defer rows.Close()
	sequence := 0
	for rows.Next() {
		var item ExportRow
		var created string
		if err := rows.Scan(&item.Event.ID, &item.Event.OrganizationID, &item.Event.ActorID, &item.Event.ObjectType, &item.Event.ObjectID, &item.Event.Action, &item.Event.Result, &item.Event.RequestID, &item.Event.Detail, &created); err != nil {
			return err
		}
		item.Event.CreatedAt = sqlite.TimeOrZero(created)
		sequence++
		item.Sequence = sequence
		body, err := json.Marshal(item)
		if err != nil {
			return err
		}
		if _, err := dst.Write(append(body, '\n')); err != nil {
			return err
		}
		if err := requestContext.Err(); err != nil {
			return err
		}
	}
	return rows.Err()
}
func (e *Exporter) Since(ctx context.Context, objectID string, after time.Time) ([]domain.AuditEvent, error) {
	rows, err := e.DB.QueryContext(ctx, `SELECT id,organization_id,COALESCE(actor_id,''),object_type,object_id,action,result,request_id,detail,created_at FROM audit_events WHERE object_id=? AND created_at>? ORDER BY created_at,id`, objectID, sqlite.FormatTime(after))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []domain.AuditEvent
	for rows.Next() {
		var item domain.AuditEvent
		var created string
		if err := rows.Scan(&item.ID, &item.OrganizationID, &item.ActorID, &item.ObjectType, &item.ObjectID, &item.Action, &item.Result, &item.RequestID, &item.Detail, &created); err != nil {
			return nil, err
		}
		item.CreatedAt = sqlite.TimeOrZero(created)
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(result) == 0 {
		return nil, domain.ErrNotFound
	}
	return result, nil
}

var _ = sql.ErrNoRows
var _ = errors.Is
