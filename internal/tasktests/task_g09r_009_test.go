package tasktests_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/jurisdiction"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
)

func TestCanceledJurisdictionClaimKeepsProposalAvailable(t *testing.T) {
	fixture := testingutil.Open(t)
	otherOrg := "org-g09r-009-receiver"
	if _, err := fixture.DB.Exec("INSERT OR IGNORE INTO organizations(id,name,kind,created_at) VALUES(?,?,?,?)", otherOrg, "接收机构", "regulator", time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	incidentID := fixture.CreateIncident(t, "取消交接领取")
	service := jurisdiction.New(fixture.DB, &fixture.Audit, &fixture.Outbox, time.Minute)
	proposal, err := service.Propose(context.Background(), jurisdiction.ProposeInput{IncidentID: incidentID, FromOrgID: fixture.OrgID, ToOrgID: otherOrg, ActorID: fixture.UserID, RequestID: "task-g09r-009"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.Claim(ctx, proposal.ID, "stopped-worker", "task-g09r-009"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled claim error = %v", err)
	}
	var status, owner string
	if err := fixture.DB.QueryRow("SELECT status,COALESCE(owner_id,'') FROM jurisdiction_transfers WHERE id=?", proposal.ID).Scan(&status, &owner); err != nil {
		t.Fatal(err)
	}
	if status != string(domain.TransferProposed) || owner != "" {
		t.Fatalf("canceled claim changed transfer: status=%s owner=%q", status, owner)
	}
	claimed, err := service.Claim(context.Background(), proposal.ID, "healthy-worker", "task-g09r-009-retry")
	if err != nil || claimed.Status != domain.TransferClaimed || claimed.OwnerID != "healthy-worker" {
		t.Fatalf("normal claim=%+v err=%v", claimed, err)
	}
}
