package jurisdiction

import (
	"context"
	"errors"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"testing"
	"time"
)

func TestTransferClaimAccept(t *testing.T) {
	f := testingutil.Open(t)
	other := "org-other"
	if _, err := f.DB.Exec(`INSERT OR IGNORE INTO organizations(id,name,kind,created_at) VALUES(?,?,?,?)`, other, "Other", "regulator", time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	id := f.CreateIncident(t, "handoff")
	service := New(f.DB, &f.Audit, &f.Outbox, 30*time.Second)
	item, err := service.Propose(context.Background(), ProposeInput{IncidentID: id, FromOrgID: f.OrgID, ToOrgID: other, ActorID: f.UserID, RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := service.Claim(context.Background(), item.ID, f.UserID, "req")
	if err != nil {
		t.Fatal(err)
	}
	if claimed.Status != domain.TransferClaimed {
		t.Fatal("not claimed")
	}
	if err := service.Accept(context.Background(), item.ID, f.UserID, "req"); err != nil {
		t.Fatal(err)
	}
}
func TestTransferRejectsStaleOwner(t *testing.T) {
	f := testingutil.Open(t)
	other := "org-other"
	if _, err := f.DB.Exec(`INSERT OR IGNORE INTO organizations(id,name,kind,created_at) VALUES(?,?,?,?)`, other, "Other", "regulator", time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	id := f.CreateIncident(t, "handoff")
	service := New(f.DB, &f.Audit, &f.Outbox, 30*time.Second)
	item, err := service.Propose(context.Background(), ProposeInput{IncidentID: id, FromOrgID: f.OrgID, ToOrgID: other, ActorID: f.UserID, RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Claim(context.Background(), item.ID, "owner-a", "req"); err != nil {
		t.Fatal(err)
	}
	if err := service.Accept(context.Background(), item.ID, "owner-b", "req"); !errors.Is(err, domain.ErrLeaseLost) {
		t.Fatalf("err=%v", err)
	}
}
func TestReclaimExpiredTransfer(t *testing.T) {
	f := testingutil.Open(t)
	other := "org-other"
	if _, err := f.DB.Exec(`INSERT OR IGNORE INTO organizations(id,name,kind,created_at) VALUES(?,?,?,?)`, other, "Other", "regulator", time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	id := f.CreateIncident(t, "reclaim")
	service := New(f.DB, &f.Audit, &f.Outbox, time.Second)
	item, err := service.Propose(context.Background(), ProposeInput{IncidentID: id, FromOrgID: f.OrgID, ToOrgID: other, ActorID: f.UserID, RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Claim(context.Background(), item.ID, "owner", "req"); err != nil {
		t.Fatal(err)
	}
	count, err := service.ReclaimExpired(context.Background(), time.Now().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("reclaimed=%d", count)
	}
}
