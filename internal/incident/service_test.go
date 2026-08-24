package incident_test

import (
	"context"
	"errors"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/incident"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"testing"
)

func TestCreateIncidentPersistsAuditAndOutbox(t *testing.T) {
	f := testingutil.Open(t)
	item, err := f.Incident.Create(context.Background(), incident.CreateInput{OrganizationID: f.OrgID, ActorID: f.UserID, Title: "suspect cabbage", Severity: "critical", RequestID: "req-1"})
	if err != nil {
		t.Fatal(err)
	}
	if item.Status != domain.IncidentInvestigating {
		t.Fatal("wrong initial status")
	}
	var audits, events int
	if err := f.DB.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE object_id=?`, item.ID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if err := f.DB.QueryRow(`SELECT COUNT(*) FROM outbox_events WHERE aggregate_id=?`, item.ID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if audits != 1 || events != 1 {
		t.Fatalf("audit=%d events=%d", audits, events)
	}
}
func TestMoveRejectsIllegalAndUsesVersion(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "investigation")
	if err := f.Incident.Move(context.Background(), id, f.UserID, "req", domain.IncidentClosed, 1); err != nil {
		t.Fatal(err)
	}
	if err := f.Incident.Move(context.Background(), id, f.UserID, "req", domain.IncidentContained, 2); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("err=%v", err)
	}
	if err := f.Incident.Move(context.Background(), id, f.UserID, "req", domain.IncidentClosed, 1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale version err=%v", err)
	}
}
func TestRegisterLotChecksIncidentAndDuplicate(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "lot trace")
	lot, err := f.Incident.RegisterLot(context.Background(), incident.LotInput{IncidentID: id, ExternalRef: "河北-001", Origin: "康保收购点", ActorID: f.UserID, RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	if lot.Status != domain.LotSuspect {
		t.Fatal("wrong lot status")
	}
	if _, err := f.Incident.RegisterLot(context.Background(), incident.LotInput{IncidentID: id, ExternalRef: "河北-001", Origin: "康保收购点", ActorID: f.UserID, RequestID: "req"}); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Fatalf("duplicate err=%v", err)
	}
}
func TestLotLinkRejectsCycle(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "lineage")
	a := f.CreateLot(t, id, "a", "farm")
	b := f.CreateLot(t, id, "b", "market")
	if err := f.Incident.LinkLots(context.Background(), a, b, "split", f.UserID, "req"); err != nil {
		t.Fatal(err)
	}
	if err := f.Incident.LinkLots(context.Background(), b, a, "return", f.UserID, "req"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("cycle err=%v", err)
	}
}
func TestCanceledCreateDoesNotPersist(t *testing.T) {
	f := testingutil.Open(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.Incident.Create(ctx, incident.CreateInput{OrganizationID: f.OrgID, ActorID: f.UserID, Title: "cancelled", RequestID: "req"}); err == nil {
		t.Fatal("canceled create succeeded")
	}
	var count int
	if err := f.DB.QueryRow(`SELECT COUNT(*) FROM incidents WHERE title='cancelled'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("canceled create persisted")
	}
}
func TestRepositoryListsByOrganization(t *testing.T) {
	f := testingutil.Open(t)
	for i := 0; i < 3; i++ {
		f.CreateIncident(t, "incident")
	}
	page, err := incident.NewRepository(f.DB).List(context.Background(), f.OrgID, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 3 || len(page.Items) != 2 || page.Limit != 2 || page.Offset != 1 {
		t.Fatalf("page=%+v", page)
	}
}
