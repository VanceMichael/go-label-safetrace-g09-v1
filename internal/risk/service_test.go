package risk

import (
	"context"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/evidence"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/sampling"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"testing"
)

func TestPublishRiskVersionsAndHistory(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "risk revisions")
	service := New(f.DB, &f.Audit, &f.Outbox)
	for _, conclusion := range []string{"negative", "positive"} {
		item, err := service.Publish(context.Background(), PublishInput{IncidentID: id, Conclusion: conclusion, Rationale: "review", ActorID: f.UserID, OrganizationID: f.OrgID, RequestID: "req"})
		if err != nil {
			t.Fatal(err)
		}
		if item.Version < 1 || item.Version > 2 {
			t.Fatalf("version=%d", item.Version)
		}
	}
	latest, err := service.Latest(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if latest.Version != 2 || latest.Conclusion != "positive" {
		t.Fatalf("latest=%+v", latest)
	}
	history, err := NewRepository(f.DB).History(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 {
		t.Fatalf("history=%d", len(history))
	}
}
func TestPositiveSampleCount(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "positive count")
	lot := f.CreateLot(t, id, "lot", "farm")
	samples := sampling.New(f.DB, &f.Audit, &f.Outbox, evidence.NewMemoryStore())
	sample, err := samples.Collect(context.Background(), sampling.CollectInput{LotID: lot, UserID: f.UserID, OrganizationID: f.OrgID, EvidenceURI: "uri", Payload: "x", RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := samples.Seal(context.Background(), sample.ID, f.UserID, f.OrgID, "req"); err != nil {
		t.Fatal(err)
	}
	if err := samples.Send(context.Background(), sample.ID, f.UserID, f.OrgID, "req"); err != nil {
		t.Fatal(err)
	}
	if _, err := samples.AddResult(context.Background(), sampling.ResultInput{SampleID: sample.ID, LaboratoryOrgID: f.OrgID, Analyte: "a", Conclusion: "positive", ActorID: f.UserID, RequestID: "req"}); err != nil {
		t.Fatal(err)
	}
	count, err := New(f.DB, &f.Audit, &f.Outbox).PositiveSamples(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count=%d", count)
	}
}
