package worker

import (
	"context"
	"errors"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/outbox"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"testing"
	"time"
)

func TestRecoveryFindsExpiredLeases(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "recovery")
	var event string
	if err := f.DB.QueryRow(`SELECT id FROM outbox_events WHERE aggregate_id=?`, id).Scan(&event); err != nil {
		t.Fatal(err)
	}
	service := outbox.New(f.DB)
	if _, err := service.Claim(context.Background(), "old-worker", -time.Minute, time.Now()); err != nil {
		t.Fatal(err)
	}
	page, err := NewRecovery(f.DB).Recover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].ID != event {
		t.Fatalf("page=%+v", page)
	}
}
func TestRecoveryRequeueAndTerminal(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "recovery actions")
	var event string
	if err := f.DB.QueryRow(`SELECT id FROM outbox_events WHERE aggregate_id=?`, id).Scan(&event); err != nil {
		t.Fatal(err)
	}
	recovery := NewRecovery(f.DB)
	if err := recovery.Requeue(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if err := recovery.MarkTerminal(context.Background(), event, errors.New("bad payload")); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := f.DB.QueryRow(`SELECT status FROM outbox_events WHERE id=?`, event).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "dead" {
		t.Fatalf("status=%s", status)
	}
}
