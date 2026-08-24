package recall

import (
	"context"
	"errors"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/risk"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"testing"
	"time"
)

func TestRecallCreatePublishClaimResolveClose(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "recall")
	riskItem, err := risk.New(f.DB, &f.Audit, &f.Outbox).Publish(context.Background(), risk.PublishInput{IncidentID: id, Conclusion: "positive", Rationale: "contamination", ActorID: f.UserID, OrganizationID: f.OrgID, RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	lot := f.CreateLot(t, id, "lot", "market")
	service := New(f.DB, &f.Audit, &f.Outbox)
	item, err := service.Create(context.Background(), id, riskItem.ID, f.UserID, f.OrgID, "req", []TargetInput{{OrganizationID: f.OrgID, LotID: lot}})
	if err != nil {
		t.Fatal(err)
	}
	published, err := service.Publish(context.Background(), item.ID, f.UserID, f.OrgID, "req")
	if err != nil {
		t.Fatal(err)
	}
	if published.Status != domain.RecallPublished {
		t.Fatal("not published")
	}
	targets, err := NewRepository(f.DB).PendingTargets(context.Background(), item.ID)
	if err != nil || len(targets) != 1 {
		t.Fatalf("targets=%v err=%v", targets, err)
	}
	claimed, err := service.ClaimTarget(context.Background(), targets[0].ID, f.UserID, "req", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Resolve(context.Background(), claimed.ID, f.UserID, f.UserID, f.OrgID, "req", "destroy", "proof://a", "digest"); err != nil {
		t.Fatal(err)
	}
	if err := service.Close(context.Background(), item.ID, f.UserID, f.OrgID, "req"); err != nil {
		t.Fatal(err)
	}
}
func TestRecallCloseBlockedByOpenTarget(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "recall blocked")
	riskItem, err := risk.New(f.DB, &f.Audit, &f.Outbox).Publish(context.Background(), risk.PublishInput{IncidentID: id, Conclusion: "positive", Rationale: "contamination", ActorID: f.UserID, OrganizationID: f.OrgID, RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	lot := f.CreateLot(t, id, "lot", "market")
	service := New(f.DB, &f.Audit, &f.Outbox)
	item, err := service.Create(context.Background(), id, riskItem.ID, f.UserID, f.OrgID, "req", []TargetInput{{OrganizationID: f.OrgID, LotID: lot}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Publish(context.Background(), item.ID, f.UserID, f.OrgID, "req"); err != nil {
		t.Fatal(err)
	}
	if err := service.Close(context.Background(), item.ID, f.UserID, f.OrgID, "req"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("err=%v", err)
	}
}
func TestRecallSummary(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "summary")
	riskItem, err := risk.New(f.DB, &f.Audit, &f.Outbox).Publish(context.Background(), risk.PublishInput{IncidentID: id, Conclusion: "positive", Rationale: "x", ActorID: f.UserID, OrganizationID: f.OrgID, RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	lot := f.CreateLot(t, id, "lot", "market")
	service := New(f.DB, &f.Audit, &f.Outbox)
	item, err := service.Create(context.Background(), id, riskItem.ID, f.UserID, f.OrgID, "req", []TargetInput{{OrganizationID: f.OrgID, LotID: lot}})
	if err != nil {
		t.Fatal(err)
	}
	summary, err := service.Summary(context.Background(), item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Total != 1 || summary.Pending != 1 || summary.Eligible {
		t.Fatalf("summary=%+v", summary)
	}
}
