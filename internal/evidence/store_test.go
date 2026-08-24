package evidence

import (
	"context"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"io"
	"strings"
	"testing"
)

func TestMemoryStoreCopiesBytesAndClosesReaders(t *testing.T) {
	store := NewMemoryStore()
	digest, err := store.Put(context.Background(), "evidence://a", strings.NewReader("sealed proof"))
	if err != nil {
		t.Fatal(err)
	}
	if len(digest) != 64 {
		t.Fatalf("digest=%s", digest)
	}
	reader, err := store.Open(context.Background(), "evidence://a")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	reader.Close()
	if string(body) != "sealed proof" {
		t.Fatalf("body=%q", body)
	}
	if !store.Exists("evidence://a") {
		t.Fatal("stored evidence missing")
	}
}
func TestMemoryStoreNotFoundAndDelete(t *testing.T) {
	store := NewMemoryStore()
	if _, err := store.Open(context.Background(), "missing"); err != domain.ErrNotFound {
		t.Fatalf("err=%v", err)
	}
	if err := store.Delete(context.Background(), "missing"); err != domain.ErrNotFound {
		t.Fatalf("delete err=%v", err)
	}
	if _, err := store.Put(context.Background(), "", strings.NewReader("x")); err != domain.ErrValidation {
		t.Fatalf("empty uri err=%v", err)
	}
}
func TestMemoryStoreContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := NewMemoryStore()
	if _, err := store.Put(ctx, "evidence://c", strings.NewReader("x")); err == nil {
		t.Fatal("canceled put succeeded")
	}
	if _, err := store.Open(ctx, "evidence://c"); err == nil {
		t.Fatal("canceled open succeeded")
	}
}
