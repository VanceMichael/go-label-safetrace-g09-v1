package httpapi

import (
	"context"
	"encoding/json"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/config"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthReadyAndLogin(t *testing.T) {
	f := testingutil.Open(t)
	server := New(f.DB, config.Load(), slog.Default())
	handler := server.Handler()
	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != 200 {
		t.Fatalf("health=%d", health.Code)
	}
	ready := httptest.NewRecorder()
	handler.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if ready.Code != 200 {
		t.Fatalf("ready=%d", ready.Code)
	}
	loginBody := strings.NewReader(`{"email":"admin@test.local","password":"secret"}`)
	login := httptest.NewRecorder()
	handler.ServeHTTP(login, httptest.NewRequest(http.MethodPost, "/v1/auth/login", loginBody))
	if login.Code != 200 {
		t.Fatalf("login=%d body=%s", login.Code, login.Body.String())
	}
	var response map[string]any
	if err := json.Unmarshal(login.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response["token"] == nil {
		t.Fatal("missing token")
	}
}
func TestProtectedRouteRequiresTokenAndUsesRequestID(t *testing.T) {
	f := testingutil.Open(t)
	server := New(f.DB, config.Load(), slog.Default())
	handler := server.Handler()
	unauth := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/v1/incidents", strings.NewReader(`{"title":"x"}`))
	request.Header.Set("X-Request-ID", "req-visible")
	handler.ServeHTTP(unauth, request)
	if unauth.Code != 401 || unauth.Header().Get("X-Request-ID") != "req-visible" {
		t.Fatalf("code=%d id=%s", unauth.Code, unauth.Header().Get("X-Request-ID"))
	}
}
func TestUnknownRouteUsesStableError(t *testing.T) {
	f := testingutil.Open(t)
	server := New(f.DB, config.Load(), slog.Default())
	login, err := server.Auth.Login(context.Background(), "admin@test.local", "secret")
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/nope", nil)
	req.Header.Set("Authorization", "Bearer "+login.Token)
	handler := server.Handler()
	handler.ServeHTTP(rec, req)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), "not_found") {
		t.Fatalf("response=%d %s", rec.Code, rec.Body.String())
	}
}
