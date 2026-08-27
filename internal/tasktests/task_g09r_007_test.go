package tasktests_test

import (
	"context"
	"errors"
	"testing"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/evidence"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/sampling"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
)

func TestCanceledSampleSealPreservesCollectedState(t *testing.T) {
	fixture := testingutil.Open(t)
	incidentID := fixture.CreateIncident(t, "取消样品封存")
	lotID := fixture.CreateLot(t, incidentID, "seal-cancel-lot", "检测前仓")
	service := sampling.New(fixture.DB, &fixture.Audit, &fixture.Outbox, evidence.NewMemoryStore())
	sample, err := service.Collect(context.Background(), sampling.CollectInput{LotID: lotID, UserID: fixture.UserID, OrganizationID: fixture.OrgID, EvidenceURI: "evidence://g09r-007", Payload: "封存前证据", RequestID: "task-g09r-007"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.Seal(ctx, sample.ID, fixture.UserID, fixture.OrgID, "task-g09r-007"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled seal error = %v", err)
	}
	var status string
	if err := fixture.DB.QueryRow("SELECT status FROM samples WHERE id=?", sample.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != string(domain.SampleCollected) {
		t.Fatalf("canceled seal changed status to %s", status)
	}
	sealed, err := service.Seal(context.Background(), sample.ID, fixture.UserID, fixture.OrgID, "task-g09r-007-retry")
	if err != nil || sealed.Status != domain.SampleSealed {
		t.Fatalf("normal seal=%+v err=%v", sealed, err)
	}
}
