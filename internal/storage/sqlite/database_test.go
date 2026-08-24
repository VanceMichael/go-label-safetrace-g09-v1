package sqlite

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func migrationDir(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..", "..", "migrations")
}
func openTestDB(t *testing.T) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "safetrace.db")
	db, err := Open(path, migrationDir(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
func TestOpenAppliesMigrationsAndRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "restart.db")
	db, err := Open(path, migrationDir(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO organizations(id,name,kind,created_at) VALUES('org_test','Test','regulator',?)`, FormatTime(time.Now())); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path, migrationDir(t))
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var name string
	if err := reopened.QueryRow(`SELECT name FROM organizations WHERE id='org_test'`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Test" {
		t.Fatalf("name=%q", name)
	}
}
func TestMigrationSchemaHasRelatedTables(t *testing.T) {
	db := openTestDB(t)
	tables := []string{"organizations", "users", "sessions", "incidents", "lots", "lot_links", "samples", "lab_results", "risk_assessments", "recall_orders", "recall_targets", "outbox_events", "audit_events"}
	for _, table := range tables {
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("missing table %s", table)
		}
	}
}
func TestTransactionRollsBackOnFailure(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	err := db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO organizations(id,name,kind,created_at) VALUES('org_rollback','Rollback','regulator',?)`, FormatTime(time.Now())); err != nil {
			return err
		}
		return sql.ErrNoRows
	})
	if err == nil {
		t.Fatal("expected rollback error")
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM organizations WHERE id='org_rollback'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("rollback left %d rows", count)
	}
}
func TestForeignKeysProtectIncidentRelations(t *testing.T) {
	db := openTestDB(t)
	_, err := db.Exec(`INSERT INTO lots(id,incident_id,external_ref,origin,status,version,created_at) VALUES('orphan','missing','x','origin','suspect',1,?)`, FormatTime(time.Now()))
	if err == nil {
		t.Fatal("orphan lot accepted")
	}
}
func TestContextCancellationStopsQuery(t *testing.T) {
	db := openTestDB(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := db.PingContext(ctx); err == nil {
		t.Fatal("canceled ping succeeded")
	}
}
func TestFormatAndParseTime(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)
	if got := TimeOrZero(FormatTime(now)); !got.Equal(now) {
		t.Fatalf("got %s want %s", got, now)
	}
	if !TimeOrZero("").IsZero() {
		t.Fatal("empty time not zero")
	}
}
func TestDatabaseDirectoryCreated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "state.db")
	db, err := Open(path, migrationDir(t))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := os.Stat(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
}
