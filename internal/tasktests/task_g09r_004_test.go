package tasktests_test

import (
	"context"
	"errors"
	"testing"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/trace"
)

func TestCanceledLotLinkLeavesGraphUnchanged(t *testing.T) {
	fixture := testingutil.Open(t)
	incidentID := fixture.CreateIncident(t, "取消谱系追加")
	parent := fixture.CreateLot(t, incidentID, "lineage-parent", "康保收购点")
	child := fixture.CreateLot(t, incidentID, "lineage-child", "宿迁中转站")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := fixture.Incident.LinkLots(ctx, parent, child, "shipment", fixture.UserID, "task-g09r-004"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled lineage link error = %v", err)
	}
	var links int
	if err := fixture.DB.QueryRow("SELECT COUNT(*) FROM lot_links WHERE parent_lot_id=? AND child_lot_id=?", parent, child).Scan(&links); err != nil {
		t.Fatal(err)
	}
	if links != 0 {
		t.Fatalf("canceled lineage link persisted %d edge(s)", links)
	}
	if err := fixture.Incident.LinkLots(context.Background(), parent, child, "shipment", fixture.UserID, "task-g09r-004-retry"); err != nil {
		t.Fatal(err)
	}
	connected, err := trace.New(fixture.DB, &fixture.Audit, &fixture.Outbox).Graph(context.Background(), parent)
	if err != nil || len(connected) != 2 {
		t.Fatalf("normal lineage retry graph=%d err=%v", len(connected), err)
	}
}
