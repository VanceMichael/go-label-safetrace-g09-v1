package evidence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"sync"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
)

type MemoryStore struct {
	mu    sync.RWMutex
	items map[string][]byte
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{items: make(map[string][]byte)} }
func (s *MemoryStore) Put(ctx context.Context, uri string, body io.Reader) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if uri == "" {
		return "", domain.ErrValidation
	}
	value, err := io.ReadAll(body)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(value)
	digest := hex.EncodeToString(sum[:])
	s.mu.Lock()
	s.items[uri] = append([]byte(nil), value...)
	s.mu.Unlock()
	return digest, nil
}
func (s *MemoryStore) Open(ctx context.Context, uri string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	value, ok := s.items[uri]
	copyValue := append([]byte(nil), value...)
	s.mu.RUnlock()
	if !ok {
		return nil, domain.ErrNotFound
	}
	return io.NopCloser(&bytesReader{value: copyValue}), nil
}
func (s *MemoryStore) Delete(ctx context.Context, uri string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[uri]; !ok {
		return domain.ErrNotFound
	}
	delete(s.items, uri)
	return nil
}
func (s *MemoryStore) Exists(uri string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.items[uri]
	return ok
}

type bytesReader struct {
	value  []byte
	offset int
}

func (r *bytesReader) Read(p []byte) (int, error) {
	if r.offset >= len(r.value) {
		return 0, io.EOF
	}
	n := copy(p, r.value[r.offset:])
	r.offset += n
	return n, nil
}

var _ = errors.Is
