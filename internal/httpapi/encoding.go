package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Decoder struct {
	MaxBody int64
	Strict  bool
}

func NewDecoder() *Decoder { return &Decoder{MaxBody: 1 << 20, Strict: true} }
func (d *Decoder) Decode(r *http.Request, dst any) error {
	limit := d.MaxBody
	if limit <= 0 {
		limit = 1 << 20
	}
	body := http.MaxBytesReader(nil, r.Body, limit)
	defer body.Close()
	decoder := json.NewDecoder(body)
	if d.Strict {
		decoder.DisallowUnknownFields()
	}
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("decode request: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("request contains multiple JSON values")
	}
	return nil
}
func ParseLimitOffset(r *http.Request) (int, int, error) {
	limit := 50
	offset := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			return 0, 0, fmt.Errorf("invalid limit")
		}
		limit = value
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			return 0, 0, fmt.Errorf("invalid offset")
		}
		offset = value
	}
	return limit, offset, nil
}
func ParseTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	value, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid timestamp: %w", err)
	}
	return value, nil
}
func SetCacheHeaders(w http.ResponseWriter, etag string, expires time.Duration) {
	if etag != "" {
		w.Header().Set("ETag", strconv.Quote(etag))
	}
	if expires > 0 {
		w.Header().Set("Cache-Control", fmt.Sprintf("max-age=%d", int(expires.Seconds())))
	}
}
func IfNoneMatch(r *http.Request, etag string) bool {
	return etag != "" && strings.Trim(r.Header.Get("If-None-Match"), "\"") == etag
}
