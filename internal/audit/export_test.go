package audit_test

import (
	"bytes"
	"context"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/audit"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"strings"
	"testing"
	"time"
)

func TestAuditListAndJSONLExport(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "audit")
	page, err := audit.New(f.DB).List(context.Background(), "incident", id, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total < 1 || len(page.Items) < 1 {
		t.Fatalf("page=%+v", page)
	}
	var out bytes.Buffer
	if err := audit.NewExporter(f.DB).JSONL(context.Background(), "incident", id, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "create") || !strings.HasSuffix(out.String(), "\n") {
		t.Fatalf("export=%q", out.String())
	}
}
func TestAuditSinceRequiresEvents(t *testing.T) {
	f := testingutil.Open(t)
	id := f.CreateIncident(t, "audit since")
	events, err := audit.NewExporter(f.DB).Since(context.Background(), id, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 {
		t.Fatal("no events")
	}
}
