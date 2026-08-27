package sampling

import (
	"context"
	"database/sql"
	"errors"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/evidence"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"testing"
)

func TestCollectSealSendResult(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "sample flow")
	lot := f.CreateLot(t, id, "lot-a", "farm")
	service := New(f.DB, &f.Audit, &f.Outbox, evidence.NewMemoryStore())
	sample, err := service.Collect(context.Background(), CollectInput{LotID: lot, UserID: f.UserID, OrganizationID: f.OrgID, EvidenceURI: "evidence://sample-a", Payload: "formaldehyde swab", RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Seal(context.Background(), sample.ID, f.UserID, f.OrgID, "req"); err != nil {
		t.Fatal(err)
	}
	if err := service.Send(context.Background(), sample.ID, f.UserID, f.OrgID, "req"); err != nil {
		t.Fatal(err)
	}
	result, err := service.AddResult(context.Background(), ResultInput{SampleID: sample.ID, LaboratoryOrgID: f.OrgID, Analyte: "formaldehyde", Conclusion: "positive", Value: 3.2, Unit: "mg/kg", SignedBy: f.UserID, ActorID: f.UserID, RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Conclusion != "positive" {
		t.Fatal("wrong conclusion")
	}
	var status string
	if err := f.DB.QueryRow(`SELECT status FROM samples WHERE id=?`, sample.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != string(domain.SampleConcluded) {
		t.Fatalf("status=%s", status)
	}
}
func TestSealCancelledKeepsCollected(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "cancel seal")
	lot := f.CreateLot(t, id, "lot-a", "farm")
	service := New(f.DB, &f.Audit, &f.Outbox, nil)
	sample, err := service.Collect(context.Background(), CollectInput{LotID: lot, UserID: f.UserID, OrganizationID: f.OrgID, EvidenceURI: "uri", Payload: "body", RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.Seal(ctx, sample.ID, f.UserID, f.OrgID, "req"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v want context.Canceled", err)
	}
	var status string
	if err := f.DB.QueryRow(`SELECT status FROM samples WHERE id=?`, sample.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != string(domain.SampleCollected) {
		t.Fatalf("status=%s want collected", status)
	}
	var sealed sql.NullString
	if err := f.DB.QueryRow(`SELECT sealed_at FROM samples WHERE id=?`, sample.ID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if sealed.Valid && sealed.String != "" {
		t.Fatalf("sealed_at=%s want unset", sealed.String)
	}
	if _, err := service.Seal(context.Background(), sample.ID, f.UserID, f.OrgID, "req"); err != nil {
		t.Fatalf("seal after cancelled request failed: %v", err)
	}
	if err := f.DB.QueryRow(`SELECT status FROM samples WHERE id=?`, sample.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != string(domain.SampleSealed) {
		t.Fatalf("status=%s want sealed", status)
	}
}
func TestSampleIllegalTransition(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "sample invalid")
	lot := f.CreateLot(t, id, "lot-a", "farm")
	service := New(f.DB, &f.Audit, &f.Outbox, nil)
	sample, err := service.Collect(context.Background(), CollectInput{LotID: lot, UserID: f.UserID, OrganizationID: f.OrgID, EvidenceURI: "uri", Payload: "body", RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Send(context.Background(), sample.ID, f.UserID, f.OrgID, "req"); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("err=%v", err)
	}
}
func TestBatchResultRequiresSentSample(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "result invalid")
	lot := f.CreateLot(t, id, "lot-a", "farm")
	service := New(f.DB, &f.Audit, &f.Outbox, nil)
	sample, err := service.Collect(context.Background(), CollectInput{LotID: lot, UserID: f.UserID, OrganizationID: f.OrgID, EvidenceURI: "uri", Payload: "body", RequestID: "req"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddResult(context.Background(), ResultInput{SampleID: sample.ID, LaboratoryOrgID: f.OrgID, Analyte: "x", Conclusion: "positive", ActorID: f.UserID, RequestID: "req"}); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("err=%v", err)
	}
}
