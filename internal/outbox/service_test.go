package outbox_test

import (
	"context"
	"database/sql"
	"errors"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/outbox"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"testing"
	"time"
)

func seedOutbox(t *testing.T) (*testingutil.Fixture, string) {
	t.Helper()
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "outbox")
	var event string
	if err := f.DB.QueryRow(`SELECT id FROM outbox_events WHERE aggregate_id=? LIMIT 1`, id).Scan(&event); err != nil {
		t.Fatal(err)
	}
	return f, event
}
func TestClaimAndAckRequiresOwner(t *testing.T) {
	f, event := seedOutbox(t)
	service := outbox.New(f.DB)
	claimed, err := service.Claim(context.Background(), "worker-a", time.Minute, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if claimed.ID != event || claimed.LeaseOwner != "worker-a" {
		t.Fatalf("claimed=%+v", claimed)
	}
	if err := service.Ack(context.Background(), event, "worker-b"); !errors.Is(err, domain.ErrLeaseLost) {
		t.Fatalf("stale ack err=%v", err)
	}
	if err := service.Ack(context.Background(), event, "worker-a"); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := f.DB.QueryRow(`SELECT status FROM outbox_events WHERE id=?`, event).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "delivered" {
		t.Fatalf("status=%s", status)
	}
}
func TestClaimNoRowsIsStable(t *testing.T) {
	f := testingutil.Open(t)
	service := outbox.New(f.DB)
	_, err := service.Claim(context.Background(), "worker", time.Minute, time.Now())
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("err=%v", err)
	}
}
func TestFailureMakesEventAvailableLater(t *testing.T) {
	f, event := seedOutbox(t)
	service := outbox.New(f.DB)
	claimed, err := service.Claim(context.Background(), "worker", time.Minute, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Fail(context.Background(), event, "worker", time.Now().Add(time.Hour), errors.New("remote timeout")); err != nil {
		t.Fatal(err)
	}
	var available string
	if err := f.DB.QueryRow(`SELECT available_at FROM outbox_events WHERE id=?`, event).Scan(&available); err != nil {
		t.Fatal(err)
	}
	if available == "" || claimed.Attempts < 1 {
		t.Fatal("failure not recorded")
	}
}
func TestDeadEventRetainsCause(t *testing.T) {
	f, event := seedOutbox(t)
	service := outbox.New(f.DB)
	if _, err := service.Claim(context.Background(), "worker", time.Minute, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := service.Dead(context.Background(), event, "worker", errors.New("permanent")); err != nil {
		t.Fatal(err)
	}
	var status, cause string
	if err := f.DB.QueryRow(`SELECT status,last_error FROM outbox_events WHERE id=?`, event).Scan(&status, &cause); err != nil {
		t.Fatal(err)
	}
	if status != "dead" || cause != "permanent" {
		t.Fatalf("%s %s", status, cause)
	}
}
func TestPendingCount(t *testing.T) {
	f, _ := seedOutbox(t)
	count, err := outbox.New(f.DB).Pending(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if count < 1 {
		t.Fatalf("count=%d", count)
	}
}
