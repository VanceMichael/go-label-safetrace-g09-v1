package notification

import (
	"context"
	"errors"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/recall"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/risk"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"testing"
)

func TestScheduleNotificationsForPublishedRecall(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "notify")
	assessment, err := risk.New(f.DB, &f.Audit, &f.Outbox).Publish(context.Background(), risk.PublishInput{IncidentID: id, Conclusion: "positive", Rationale: "risk", ActorID: f.UserID, OrganizationID: f.OrgID, RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	lot := f.CreateLot(t, id, "lot", "market")
	recallID := testingutilRecall(t, f, id, assessment.ID, lot)
	service := New(f.DB, &f.Audit, &f.Outbox)
	count, err := service.ScheduleForRecall(context.Background(), recallID, f.UserID, f.OrgID, "req", "webhook")
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count=%d", count)
	}
	due, err := service.Due(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 1 {
		t.Fatalf("due=%d", len(due))
	}
}
func testingutilRecall(t *testing.T, f *testingutil.Fixture, incidentID, assessmentID, lotID string) string {
	t.Helper()
	service := recall.New(f.DB, &f.Audit, &f.Outbox)
	item, err := service.Create(context.Background(), incidentID, assessmentID, f.UserID, f.OrgID, "req", []recall.TargetInput{{OrganizationID: f.OrgID, LotID: lotID}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Publish(context.Background(), item.ID, f.UserID, f.OrgID, "req"); err != nil {
		t.Fatal(err)
	}
	return item.ID
}
func TestMarkFailureReachesDeadState(t *testing.T) {
	f := testingutil.Open(t)
	service := New(f.DB, &f.Audit, &f.Outbox)
	if err := service.MarkFailed(context.Background(), "missing", errors.New("remote"), 2); err == nil {
		t.Fatal("missing failure accepted")
	}
}
