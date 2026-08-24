package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type Transaction struct {
	tx      *sql.Tx
	started time.Time
}

func Begin(ctx context.Context, db *DB) (*Transaction, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &Transaction{tx: tx, started: time.Now()}, nil
}
func (t *Transaction) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return t.tx.ExecContext(ctx, query, args...)
}
func (t *Transaction) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return t.tx.QueryContext(ctx, query, args...)
}
func (t *Transaction) Commit() error {
	if t == nil || t.tx == nil {
		return fmt.Errorf("nil transaction")
	}
	return t.tx.Commit()
}
func (t *Transaction) Rollback() error {
	if t == nil || t.tx == nil {
		return nil
	}
	return t.tx.Rollback()
}
func (t *Transaction) Age() time.Duration { return time.Since(t.started) }
func WithTransaction(ctx context.Context, db *DB, fn func(*Transaction) error) error {
	transaction, err := Begin(ctx, db)
	if err != nil {
		return err
	}
	if err := fn(transaction); err != nil {
		_ = transaction.Rollback()
		return err
	}
	return transaction.Commit()
}
