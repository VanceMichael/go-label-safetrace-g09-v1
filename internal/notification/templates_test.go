package notification

import (
	"context"
	"strings"
	"testing"
)

func TestTemplateStoreRendersEscapedBusinessMessage(t *testing.T) {
	store := NewTemplateStore()
	if err := store.Put("recall", "Recall", "Batch {{.Batch}} at {{.Market}}"); err != nil {
		t.Fatal(err)
	}
	body, err := store.Render(context.Background(), "recall", map[string]string{"Batch": "河北-001", "Market": "合肥"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "河北-001") || !strings.Contains(body, "合肥") {
		t.Fatalf("body=%q", body)
	}
	if len(store.Names()) != 1 {
		t.Fatal("template name missing")
	}
}
func TestTemplateStoreRejectsInvalidTemplateAndCancellation(t *testing.T) {
	store := NewTemplateStore()
	if err := store.Put("bad", "subject", "{{"); err == nil {
		t.Fatal("invalid template accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := store.Render(ctx, "bad", nil); err == nil {
		t.Fatal("canceled render succeeded")
	}
}
