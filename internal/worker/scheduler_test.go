package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestSchedulerRegistrationAndRun(t *testing.T) {
	scheduler := NewScheduler()
	called := false
	if err := scheduler.Register("audit", func(context.Context) error { called = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := scheduler.Run(context.Background(), "audit"); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("task not called")
	}
	if err := scheduler.Register("audit", func(context.Context) error { return nil }); !errors.Is(err, ErrDuplicateTask) {
		t.Fatalf("duplicate err=%v", err)
	}
}
func TestSchedulerRejectsConcurrentRun(t *testing.T) {
	scheduler := NewScheduler()
	started := make(chan struct{})
	release := make(chan struct{})
	if err := scheduler.Register("blocking", func(context.Context) error { close(started); <-release; return nil }); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- scheduler.Run(context.Background(), "blocking") }()
	<-started
	if err := scheduler.Run(context.Background(), "blocking"); !errors.Is(err, ErrTaskRunning) {
		t.Fatalf("err=%v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
func TestSchedulerCancellationAndNames(t *testing.T) {
	scheduler := NewScheduler()
	if err := scheduler.Register("cancel", func(ctx context.Context) error { return ctx.Err() }); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := scheduler.Run(ctx, "cancel"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v", err)
	}
	if len(scheduler.Names()) != 1 {
		t.Fatal("name missing")
	}
}
func TestSchedulerPeriodicStops(t *testing.T) {
	scheduler := NewScheduler()
	var mu sync.Mutex
	count := 0
	if err := scheduler.Register("tick", func(context.Context) error { mu.Lock(); count++; mu.Unlock(); return nil }); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	scheduler.RunPeriodic(ctx, "tick", 5*time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if count == 0 {
		t.Fatal("periodic task never ran")
	}
}
