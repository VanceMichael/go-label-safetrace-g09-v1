package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Service struct {
	DB  *sqlite.DB
	Now func() time.Time
}

func New(db *sqlite.DB) *Service { return &Service{DB: db, Now: time.Now} }

func (s *Service) Record(ctx context.Context, tx *sql.Tx, organizationID, actorID, objectType, objectID, action, result, requestID string, detail any) error {
	body, err := json.Marshal(detail)
	if err != nil {
		return fmt.Errorf("marshal audit detail: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(id,organization_id,actor_id,object_type,object_id,action,result,request_id,detail,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, domain.NewID("aud"), organizationID, sqlite.NullString(actorID), objectType, objectID, action, result, requestID, string(body), sqlite.FormatTime(s.Now().UTC()))
	return err
}

func (s *Service) List(ctx context.Context, objectType, objectID string, limit, offset int) (domain.Page[domain.AuditEvent], error) {
	limit, offset = normalizePage(limit, offset)
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE object_type=? AND object_id=?`, objectType, objectID).Scan(&total); err != nil {
		return domain.Page[domain.AuditEvent]{}, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id,organization_id,COALESCE(actor_id,''),object_type,object_id,action,result,request_id,detail,created_at FROM audit_events WHERE object_type=? AND object_id=? ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?`, objectType, objectID, limit, offset)
	if err != nil {
		return domain.Page[domain.AuditEvent]{}, err
	}
	defer rows.Close()
	page := domain.Page[domain.AuditEvent]{Limit: limit, Offset: offset, Total: total}
	for rows.Next() {
		var event domain.AuditEvent
		var created string
		if err := rows.Scan(&event.ID, &event.OrganizationID, &event.ActorID, &event.ObjectType, &event.ObjectID, &event.Action, &event.Result, &event.RequestID, &event.Detail, &created); err != nil {
			return domain.Page[domain.AuditEvent]{}, err
		}
		event.CreatedAt = sqlite.TimeOrZero(created)
		page.Items = append(page.Items, event)
	}
	return page, sqlite.RequireRows(rows)
}

func normalizePage(limit, offset int) (int, int) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
