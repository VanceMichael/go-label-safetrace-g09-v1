package httpapi

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"sync"
)

type bufferedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func newBufferedResponse() *bufferedResponse {
	return &bufferedResponse{header: make(http.Header), status: 200}
}
func (r *bufferedResponse) Header() http.Header { return r.header }
func (r *bufferedResponse) WriteHeader(status int) {
	if r.status != 200 {
		return
	}
	r.status = status
}
func (r *bufferedResponse) Write(body []byte) (int, error) { return r.body.Write(body) }
func (r *bufferedResponse) Replay(w http.ResponseWriter) {
	for key, values := range r.header {
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(r.status)
	_, _ = io.Copy(w, &r.body)
}

type ResponseCache struct {
	mu    sync.RWMutex
	items map[string]bufferedResponse
}

func NewResponseCache() *ResponseCache { return &ResponseCache{items: map[string]bufferedResponse{}} }
func (c *ResponseCache) Key(org, method, path, key string) string {
	return org + "\x00" + method + "\x00" + path + "\x00" + key
}
func (c *ResponseCache) Get(ctx context.Context, key string) (bufferedResponse, bool) {
	if err := ctx.Err(); err != nil {
		return bufferedResponse{}, false
	}
	c.mu.RLock()
	value, ok := c.items[key]
	c.mu.RUnlock()
	return value, ok
}
func (c *ResponseCache) Put(ctx context.Context, key string, value bufferedResponse) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	body := append([]byte(nil), value.body.Bytes()...)
	value.body = *bytes.NewBuffer(body)
	c.mu.Lock()
	c.items[key] = value
	c.mu.Unlock()
	return nil
}
func (c *ResponseCache) Delete(key string) { c.mu.Lock(); delete(c.items, key); c.mu.Unlock() }
