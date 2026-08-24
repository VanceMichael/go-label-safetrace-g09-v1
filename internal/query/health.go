package query

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
	"time"
)

type Health struct {
	DatabaseOK       bool
	MigrationVersion int
	PendingOutbox    int
	CheckedAt        time.Time
}

func (s *Service) Health(ctx context.Context) (Health, error) {
	health := Health{CheckedAt: time.Now().UTC()}
	if err := s.DB.PingContext(ctx); err != nil {
		return health, err
	}
	health.DatabaseOK = true
	if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(version),0) FROM schema_migrations`).Scan(&health.MigrationVersion); err != nil {
		return health, fmt.Errorf("migration health: %w", err)
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox_events WHERE status='pending'`).Scan(&health.PendingOutbox); err != nil {
		return health, err
	}
	return health, nil
}
func (s *Service) HasTables(ctx context.Context, names []string) (bool, error) {
	for _, name := range names {
		var count int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&count); err != nil {
			return false, err
		}
		if count != 1 {
			return false, nil
		}
	}
	return true, nil
}
func (s *Service) Close(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

var _ = sql.ErrNoRows
var _ = sqlite.FormatTime
