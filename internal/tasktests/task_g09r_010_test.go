package tasktests_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/audit"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
)

type cancelAfterFirstWrite struct {
	buf    bytes.Buffer
	cancel context.CancelFunc
	writes int
}

func (w *cancelAfterFirstWrite) Write(p []byte) (int, error) {
	w.writes++
	n, err := w.buf.Write(p)
	if w.writes == 1 {
		w.cancel()
	}
	return n, err
}

func TestCanceledAuditExportStopsAfterCurrentRecord(t *testing.T) {
	fixture := testingutil.Open(t)
	incidentID := fixture.CreateIncident(t, "取消审计导出")
	ctx, cancel := context.WithCancel(context.Background())
	writer := &cancelAfterFirstWrite{cancel: cancel}
	err := audit.NewExporter(fixture.DB).JSONL(ctx, "incident", incidentID, writer)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled audit export error = %v", err)
	}
	if writer.writes != 1 || writer.buf.Len() == 0 {
		t.Fatalf("canceled audit export wrote %d records and %d bytes", writer.writes, writer.buf.Len())
	}
	var normal bytes.Buffer
	if err := audit.NewExporter(fixture.DB).JSONL(context.Background(), "incident", incidentID, &normal); err != nil || normal.Len() == 0 {
		t.Fatalf("normal audit export bytes=%d err=%v", normal.Len(), err)
	}
}
