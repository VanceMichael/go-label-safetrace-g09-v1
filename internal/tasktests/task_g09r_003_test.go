package tasktests_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/outbox"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
)

func TestCanceledClaimDoesNotAcquireLease(t *testing.T) {
	fixture := testingutil.Open(t)
	eventID := fixture.CreateIncident(t, "取消投递领取")
	var event string
	if err := fixture.DB.QueryRow("SELECT id FROM outbox_events WHERE aggregate_id=?", eventID).Scan(&event); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service := outbox.New(fixture.DB)
	if _, err := service.Claim(ctx, "canceled-worker", time.Minute, time.Now()); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled claim error = %v", err)
	}
	var owner, status string
	if err := fixture.DB.QueryRow("SELECT COALESCE(lease_owner,''), status FROM outbox_events WHERE id=?", event).Scan(&owner, &status); err != nil {
		t.Fatal(err)
	}
	if owner != "" || status != "pending" {
		t.Fatalf("canceled claim changed event: owner=%q status=%q", owner, status)
	}
	claimed, err := service.Claim(context.Background(), "healthy-worker", time.Minute, time.Now())
	if err != nil || claimed.ID != event || claimed.LeaseOwner != "healthy-worker" {
		t.Fatalf("healthy claim after cancellation = %+v, err=%v", claimed, err)
	}
}
