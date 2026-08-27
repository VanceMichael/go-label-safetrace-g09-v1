package trace

import (
	"context"
	"errors"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"sync"
	"testing"
)

func TestHoldReleaseDisposeLifecycle(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "lot lifecycle")
	lot := f.CreateLot(t, id, "lot-a", "farm")
	service := New(f.DB, &f.Audit, &f.Outbox)
	held, err := service.Hold(context.Background(), lot, f.UserID, "req", 1)
	if err != nil {
		t.Fatal(err)
	}
	if held.Status != domain.LotHeld || held.Version != 2 {
		t.Fatalf("held=%+v", held)
	}
	if err := service.Release(context.Background(), lot, f.UserID, "req"); err != nil {
		t.Fatal(err)
	}
	if err := service.Dispose(context.Background(), lot, f.UserID, "req"); !errors.Is(err, domain.ErrInvalidState) {
		t.Fatalf("dispose released err=%v", err)
	}
}
func TestConcurrentHoldHasOneWinner(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "concurrent hold")
	lot := f.CreateLot(t, id, "lot-a", "farm")
	service := New(f.DB, &f.Audit, &f.Outbox)
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := service.Hold(context.Background(), lot, f.UserID, "req", 1)
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, domain.ErrConflict) && !errors.Is(err, domain.ErrInvalidState) {
			t.Fatalf("unexpected err=%v", err)
		}
	}
	if successes != 1 {
		t.Fatalf("successes=%d", successes)
	}
}
func TestGraphReturnsConnectedLots(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "graph")
	a := f.CreateLot(t, id, "a", "farm")
	b := f.CreateLot(t, id, "b", "warehouse")
	c := f.CreateLot(t, id, "c", "market")
	if err := f.Incident.LinkLots(context.Background(), a, b, "ship", f.UserID, "req"); err != nil {
		t.Fatal(err)
	}
	if err := f.Incident.LinkLots(context.Background(), b, c, "split", f.UserID, "req"); err != nil {
		t.Fatal(err)
	}
	items, err := New(f.DB, &f.Audit, &f.Outbox).Graph(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("items=%d", len(items))
	}
}
func TestFilterUsesSamePredicateForCountAndRows(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "filter")
	for i, origin := range []string{"farm", "farm", "market"} {
		f.CreateLot(t, id, origin+string(rune('a'+i)), origin)
	}
	page, err := NewRepository(f.DB).Filter(context.Background(), id, Filter{Origin: "farm", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("page=%+v", page)
	}
}
func TestCanceledGraphStops(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "cancel graph")
	lot := f.CreateLot(t, id, "a", "farm")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New(f.DB, &f.Audit, &f.Outbox).Graph(ctx, lot); err == nil {
		t.Fatal("canceled graph succeeded")
	}
}
