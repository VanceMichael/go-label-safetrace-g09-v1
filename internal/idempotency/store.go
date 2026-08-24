package idempotency

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Store struct {
	DB  *sqlite.DB
	TTL time.Duration
	Now func() time.Time
}
type Result struct {
	Code  int
	Body  []byte
	Found bool
}

func New(db *sqlite.DB, ttl time.Duration) *Store {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &Store{DB: db, TTL: ttl, Now: time.Now}
}
func (s *Store) Load(ctx context.Context, organizationID, method, path, key string) (Result, error) {
	if organizationID == "" || method == "" || path == "" || key == "" {
		return Result{}, domain.ErrValidation
	}
	var code int
	var body, expires string
	err := s.DB.QueryRowContext(ctx, `SELECT response_code,response_body,expires_at FROM idempotency_records WHERE organization_id=? AND method=? AND path=? AND key=?`, organizationID, method, path, key).Scan(&code, &body, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, nil
	}
	if err != nil {
		return Result{}, fmt.Errorf("load idempotency: %w", err)
	}
	if !sqlite.TimeOrZero(expires).After(s.Now()) {
		return Result{}, nil
	}
	return Result{Code: code, Body: []byte(body), Found: true}, nil
}
func (s *Store) Save(ctx context.Context, tx *sql.Tx, organizationID, method, path, key string, code int, body []byte) error {
	if len(body) == 0 {
		body = []byte("null")
	}
	expires := s.Now().UTC().Add(s.TTL)
	_, err := tx.ExecContext(ctx, `INSERT INTO idempotency_records(organization_id,method,path,key,response_code,response_body,created_at,expires_at) VALUES(?,?,?,?,?,?,?,?)`, organizationID, method, path, key, code, string(body), sqlite.FormatTime(s.Now()), sqlite.FormatTime(expires))
	if sqlite.IsConstraint(err) {
		return domain.ErrConflict
	}
	return err
}
func (s *Store) SaveValue(ctx context.Context, tx *sql.Tx, organizationID, method, path, key string, code int, value any) error {
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return s.Save(ctx, tx, organizationID, method, path, key, code, body)
}
func (s *Store) Prune(ctx context.Context) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM idempotency_records WHERE expires_at<=?`, sqlite.FormatTime(s.Now()))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
func (s *Store) Count(ctx context.Context) (int, error) {
	var count int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM idempotency_records WHERE expires_at>?`, sqlite.FormatTime(s.Now())).Scan(&count)
	return count, err
}
