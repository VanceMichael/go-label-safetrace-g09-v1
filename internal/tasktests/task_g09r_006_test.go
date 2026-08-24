package tasktests_test

import (
	"context"
	"errors"
	"testing"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/evidence"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/sampling"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
)

func TestCanceledSampleCollectionLeavesNoSample(t *testing.T) {
	fixture := testingutil.Open(t)
	incidentID := fixture.CreateIncident(t, "取消样品采集")
	lotID := fixture.CreateLot(t, incidentID, "sample-cancel-lot", "检测前仓")
	service := sampling.New(fixture.DB, &fixture.Audit, &fixture.Outbox, evidence.NewMemoryStore())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.Collect(ctx, sampling.CollectInput{LotID: lotID, UserID: fixture.UserID, OrganizationID: fixture.OrgID, EvidenceURI: "evidence://g09r-006", Payload: "甲醛拭子", RequestID: "task-g09r-006"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled sample collection error = %v", err)
	}
	var samples int
	if err := fixture.DB.QueryRow("SELECT COUNT(*) FROM samples WHERE lot_id=?", lotID).Scan(&samples); err != nil {
		t.Fatal(err)
	}
	if samples != 0 {
		t.Fatalf("canceled sample collection persisted %d sample(s)", samples)
	}
	item, err := service.Collect(context.Background(), sampling.CollectInput{LotID: lotID, UserID: fixture.UserID, OrganizationID: fixture.OrgID, EvidenceURI: "evidence://g09r-006-retry", Payload: "甲醛拭子", RequestID: "task-g09r-006-retry"})
	if err != nil || item.Status != "collected" {
		t.Fatalf("normal sample collection=%+v err=%v", item, err)
	}
}
