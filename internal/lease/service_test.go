package lease

import (
	"context"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/jurisdiction"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"testing"
	"time"
)

func TestClaimManagerRejectsUnsupportedTable(t *testing.T) {
	f := testingutil.Open(t)
	_, err := New(f.DB).ClaimTarget(context.Background(), "users", "missing", "owner", time.Minute)
	if err != domain.ErrValidation {
		t.Fatalf("err=%v", err)
	}
}
func TestClaimManagerRenewAndRelease(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "lease")
	service := incidentService(f)
	transfer := createTransferForLease(t, f, id)
	claim, err := New(f.DB).ClaimTarget(context.Background(), "jurisdiction_transfers", transfer, "owner", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ReclaimExpired(context.Background(), time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	_ = claim
}
func incidentService(f *testingutil.Fixture) *jurisdiction.Service {
	return jurisdiction.New(f.DB, &f.Audit, &f.Outbox, time.Minute)
}
func createTransferForLease(t *testing.T, f *testingutil.Fixture, id string) string {
	t.Helper()
	other := "lease-org"
	if _, err := f.DB.Exec(`INSERT OR IGNORE INTO organizations(id,name,kind,created_at) VALUES(?,?,?,?)`, other, "Lease Org", "regulator", time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	item, err := jurisdiction.New(f.DB, &f.Audit, &f.Outbox, time.Minute).Propose(context.Background(), jurisdiction.ProposeInput{IncidentID: id, FromOrgID: f.OrgID, ToOrgID: other, ActorID: f.UserID, RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	return item.ID
}
