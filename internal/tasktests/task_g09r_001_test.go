package tasktests_test

import (
	"context"
	"errors"
	"testing"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/query"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
)

func TestCanceledOverviewStopsAggregateReads(t *testing.T) {
	fixture := testingutil.Open(t)
	id := fixture.CreateIncident(t, "概览取消")
	ctx, cancel := context.WithCancel(context.Background()); cancel()
	_, err := query.New(fixture.DB).IncidentOverview(ctx, id)
	if !errors.Is(err, context.Canceled) { t.Fatalf("canceled overview error = %v", err) }
}
