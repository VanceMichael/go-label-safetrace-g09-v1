package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/audit"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/auth"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/config"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/incident"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/jurisdiction"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/outbox"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/query"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/recall"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/risk"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/sampling"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/trace"
)

type Server struct {
	DB           *sqlite.DB
	Config       config.Config
	Logger       *slog.Logger
	Auth         *auth.Service
	Incidents    *incident.Service
	Trace        *trace.Service
	Jurisdiction *jurisdiction.Service
	Sampling     *sampling.Service
	Risk         *risk.Service
	Recall       *recall.Service
	Query        *query.Service
	Audit        *audit.Service
	Outbox       *outbox.Service
}

func New(db *sqlite.DB, cfg config.Config, logger *slog.Logger) *Server {
	a := audit.New(db)
	o := outbox.New(db)
	return &Server{DB: db, Config: cfg, Logger: logger, Auth: auth.New(db, cfg.SessionTTL), Incidents: incident.New(db, a, o), Trace: trace.New(db, a, o), Jurisdiction: jurisdiction.New(db, a, o, cfg.WorkerLease), Sampling: sampling.New(db, a, o, nil), Risk: risk.New(db, a, o), Recall: recall.New(db, a, o), Query: query.New(db), Audit: a, Outbox: o}
}
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.health)
	mux.HandleFunc("/readyz", s.ready)
	mux.HandleFunc("/v1/auth/login", s.login)
	mux.Handle("/v1/", s.withRequest(s.withAuth(http.HandlerFunc(s.api))))
	return mux
}
func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"status": "ok"})
}
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.DB.Ready(ctx); err != nil {
		writeError(w, 503, domain.ErrUnavailable, "database is not ready")
		return
	}
	writeJSON(w, 200, map[string]any{"status": "ready"})
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var input struct{ Email, Password string }
	if !decode(w, r, &input) {
		return
	}
	result, err := s.Auth.Login(r.Context(), input.Email, input.Password)
	if err != nil {
		writeError(w, 401, err, "credentials rejected")
		return
	}
	writeJSON(w, 200, map[string]any{"token": result.Token, "expires_at": result.ExpiresAt, "user": result.User})
}
func (s *Server) withRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = domain.NewID("req")
		}
		ctx := context.WithValue(r.Context(), requestKey{}, requestID)
		w.Header().Set("X-Request-ID", requestID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
func (s *Server) withAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		user, err := s.Auth.Authenticate(r.Context(), token)
		if err != nil {
			writeError(w, 401, err, "authentication required")
			return
		}
		ctx := context.WithValue(r.Context(), userKey{}, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type requestKey struct{}
type userKey struct{}

func requestID(ctx context.Context) string {
	if value, ok := ctx.Value(requestKey{}).(string); ok {
		return value
	}
	return "unknown"
}
func currentUser(ctx context.Context) domain.User {
	value, _ := ctx.Value(userKey{}).(domain.User)
	return value
}
func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/v1/")
	switch {
	case r.Method == http.MethodPost && path == "incidents":
		s.createIncident(w, r)
	case r.Method == http.MethodGet && path == "incidents":
		s.listIncidents(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(path, "incidents/") && strings.HasSuffix(path, "/overview"):
		s.overview(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/lots"):
		s.createLot(w, r)
	case r.Method == http.MethodPost && path == "auth/logout":
		s.logout(w, r)
	default:
		writeError(w, 404, domain.ErrNotFound, "route not found")
	}
}
func (s *Server) createIncident(w http.ResponseWriter, r *http.Request) {
	var input struct{ Title, Severity string }
	if !decode(w, r, &input) {
		return
	}
	user := currentUser(r.Context())
	item, err := s.Incidents.Create(r.Context(), incident.CreateInput{OrganizationID: user.OrganizationID, ActorID: user.ID, Title: input.Title, Severity: input.Severity, RequestID: requestID(r.Context())})
	if err != nil {
		writeMapped(w, err)
		return
	}
	writeJSON(w, 201, item)
}
func (s *Server) listIncidents(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r.Context())
	page, err := incident.NewRepository(s.DB).List(r.Context(), user.OrganizationID, 50, 0)
	if err != nil {
		writeMapped(w, err)
		return
	}
	writeJSON(w, 200, page)
}
func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 3 {
		writeError(w, 400, domain.ErrValidation, "incident id required")
		return
	}
	summary, err := s.Query.IncidentOverview(r.Context(), parts[1])
	if err != nil {
		writeMapped(w, err)
		return
	}
	writeJSON(w, 200, summary)
}
func (s *Server) createLot(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 3 {
		writeError(w, 400, domain.ErrValidation, "incident id required")
		return
	}
	var input struct{ ExternalRef, Origin string }
	if !decode(w, r, &input) {
		return
	}
	user := currentUser(r.Context())
	item, err := s.Incidents.RegisterLot(r.Context(), incident.LotInput{IncidentID: parts[1], ExternalRef: input.ExternalRef, Origin: input.Origin, ActorID: user.ID, RequestID: requestID(r.Context())})
	if err != nil {
		writeMapped(w, err)
		return
	}
	writeJSON(w, 201, item)
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r.Context())
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if err := s.Auth.Logout(r.Context(), user, token, requestID(r.Context())); err != nil {
		writeMapped(w, err)
		return
	}
	w.WriteHeader(204)
}
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, 400, domain.ErrValidation, "invalid JSON")
		return false
	}
	return true
}
func writeMapped(w http.ResponseWriter, err error) {
	code := 500
	message := "internal server error"
	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		code = 401
		message = "authentication required"
	case errors.Is(err, domain.ErrForbidden):
		code = 403
		message = "operation forbidden"
	case errors.Is(err, domain.ErrNotFound):
		code = 404
		message = "object not found"
	case errors.Is(err, domain.ErrConflict), errors.Is(err, domain.ErrInvalidState):
		code = 409
		message = "business state conflict"
	case errors.Is(err, domain.ErrValidation):
		code = 422
		message = "request validation failed"
	}
	writeError(w, code, err, message)
}
func writeError(w http.ResponseWriter, code int, err error, message string) {
	writeJSON(w, code, map[string]any{"error": map[string]any{"code": codeName(code), "message": message, "cause": err.Error()}})
}
func codeName(code int) string {
	switch code {
	case 401:
		return "unauthorized"
	case 403:
		return "forbidden"
	case 404:
		return "not_found"
	case 409:
		return "conflict"
	case 422:
		return "validation"
	case 503:
		return "unavailable"
	}
	return "internal_error"
}
func writeJSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}
