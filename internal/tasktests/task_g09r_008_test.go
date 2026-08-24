package tasktests_test

import (
	"context"
	"errors"
	"testing"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/risk"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
)

func TestCanceledRiskPublishCreatesNoAssessment(t *testing.T) {
	fixture := testingutil.Open(t)
	incidentID := fixture.CreateIncident(t, "取消风险发布")
	service := risk.New(fixture.DB, &fixture.Audit, &fixture.Outbox)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.Publish(ctx, risk.PublishInput{IncidentID: incidentID, Conclusion: "positive", Rationale: "污染证据待确认", ActorID: fixture.UserID, OrganizationID: fixture.OrgID, RequestID: "task-g09r-008"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled risk publish error = %v", err)
	}
	var assessments int
	if err := fixture.DB.QueryRow("SELECT COUNT(*) FROM risk_assessments WHERE incident_id=?", incidentID).Scan(&assessments); err != nil {
		t.Fatal(err)
	}
	if assessments != 0 {
		t.Fatalf("canceled risk publish persisted %d assessment(s)", assessments)
	}
	item, err := service.Publish(context.Background(), risk.PublishInput{IncidentID: incidentID, Conclusion: "positive", Rationale: "污染证据待确认", ActorID: fixture.UserID, OrganizationID: fixture.OrgID, RequestID: "task-g09r-008-retry"})
	if err != nil || item.Version != 1 {
		t.Fatalf("normal risk publish=%+v err=%v", item, err)
	}
}
