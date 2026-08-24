package query

import (
	"context"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"testing"
)

func TestIncidentOverviewAggregatesRelatedRecords(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "overview")
	f.CreateLot(t, id, "lot-a", "farm")
	f.CreateLot(t, id, "lot-b", "market")
	summary, err := New(f.DB).IncidentOverview(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Lots != 2 || summary.Incident.ID != id {
		t.Fatalf("summary=%+v", summary)
	}
}
func TestIncidentOverviewNotFound(t *testing.T) {
	f := testingutil.Open(t)
	if _, err := New(f.DB).IncidentOverview(context.Background(), "missing"); err == nil {
		t.Fatal("missing overview succeeded")
	}
}
