package tasktests_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/jurisdiction"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
)

func TestCanceledJurisdictionProposalLeavesNoTransfer(t *testing.T) {
	fixture := testingutil.Open(t)
	otherOrg := "org-g09r-005-receiver"
	if _, err := fixture.DB.Exec("INSERT OR IGNORE INTO organizations(id,name,kind,created_at) VALUES(?,?,?,?)", otherOrg, "流入地监管机构", "regulator", time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	incidentID := fixture.CreateIncident(t, "取消管辖交接")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service := jurisdiction.New(fixture.DB, &fixture.Audit, &fixture.Outbox, time.Minute)
	if _, err := service.Propose(ctx, jurisdiction.ProposeInput{IncidentID: incidentID, FromOrgID: fixture.OrgID, ToOrgID: otherOrg, ActorID: fixture.UserID, RequestID: "task-g09r-005"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled proposal error = %v", err)
	}
	var transfers int
	if err := fixture.DB.QueryRow("SELECT COUNT(*) FROM jurisdiction_transfers WHERE incident_id=?", incidentID).Scan(&transfers); err != nil {
		t.Fatal(err)
	}
	if transfers != 0 {
		t.Fatalf("canceled proposal persisted %d transfer(s)", transfers)
	}
	item, err := service.Propose(context.Background(), jurisdiction.ProposeInput{IncidentID: incidentID, FromOrgID: fixture.OrgID, ToOrgID: otherOrg, ActorID: fixture.UserID, RequestID: "task-g09r-005-retry"})
	if err != nil || item.Status != "proposed" {
		t.Fatalf("normal proposal=%+v err=%v", item, err)
	}
}
