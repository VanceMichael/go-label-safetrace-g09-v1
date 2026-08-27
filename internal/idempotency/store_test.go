package idempotency

import (
	"context"
	"database/sql"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"testing"
	"time"
)

func TestSaveAndLoadReplay(t *testing.T) {
	f := testingutil.Open(t)
	store := New(f.DB, time.Hour)
	err := f.DB.Tx(context.Background(), func(tx *sql.Tx) error {
		return store.Save(context.Background(), tx, f.OrgID, "POST", "/v1/incidents", "key-1", 201, []byte(`{"id":"inc"}`))
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := store.Load(context.Background(), f.OrgID, "POST", "/v1/incidents", "key-1")
	if err != nil {
		t.Fatal(err)
	}
	if !result.Found || result.Code != 201 || string(result.Body) != `{"id":"inc"}` {
		t.Fatalf("result=%+v", result)
	}
}
func TestIdempotencyScopeIncludesMethodAndPath(t *testing.T) {
	f := testingutil.Open(t)
	store := New(f.DB, time.Hour)
	if err := f.DB.Tx(context.Background(), func(tx *sql.Tx) error {
		return store.Save(context.Background(), tx, f.OrgID, "POST", "/v1/a", "same", 200, []byte("a"))
	}); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"GET", "/v1/a"}, {"POST", "/v1/b"}} {
		result, err := store.Load(context.Background(), f.OrgID, pair[0], pair[1], "same")
		if err != nil {
			t.Fatal(err)
		}
		if result.Found {
			t.Fatalf("unexpected collision for %v", pair)
		}
	}
}
func TestExpiredIdempotencyCanBePruned(t *testing.T) {
	f := testingutil.Open(t)
	store := New(f.DB, time.Hour)
	store.TTL = -time.Hour
	if err := f.DB.Tx(context.Background(), func(tx *sql.Tx) error {
		return store.Save(context.Background(), tx, f.OrgID, "POST", "/v1/a", "expired", 200, []byte("x"))
	}); err != nil {
		t.Fatal(err)
	}
	result, err := store.Load(context.Background(), f.OrgID, "POST", "/v1/a", "expired")
	if err != nil {
		t.Fatal(err)
	}
	if result.Found {
		t.Fatal("expired result replayed")
	}
	if _, err := store.Count(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(context.Background(), "", "POST", "/x", "k"); err != domain.ErrValidation {
		t.Fatalf("validation err=%v", err)
	}
}
