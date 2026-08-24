package testingutil

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/audit"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/auth"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/incident"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/outbox"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Fixture struct {
	DB                   *sqlite.DB
	OrgID, UserID, Token string
	Incident             incident.Service
	Audit                audit.Service
	Outbox               outbox.Service
}

func Open(t *testing.T) *Fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.db")
	db, err := sqlite.Open(path, filepath.Join("..", "..", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := auth.Bootstrap(context.Background(), db, "admin@test.local", "secret"); err != nil {
		t.Fatal(err)
	}
	var org, user string
	if err := db.QueryRow(`SELECT id FROM organizations LIMIT 1`).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	login, err := auth.New(db, 8*time.Hour).Login(context.Background(), "admin@test.local", "secret")
	if err != nil {
		t.Fatal(err)
	}
	a := audit.New(db)
	o := outbox.New(db)
	return &Fixture{DB: db, OrgID: org, UserID: user, Token: login.Token, Incident: *incident.New(db, a, o), Audit: *a, Outbox: *o}
}
func (f *Fixture) CreateIncident(t *testing.T, title string) string {
	t.Helper()
	item, err := f.Incident.Create(context.Background(), incident.CreateInput{OrganizationID: f.OrgID, ActorID: f.UserID, Title: title, Severity: "high", RequestID: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	return item.ID
}
func (f *Fixture) CreateLot(t *testing.T, incidentID, ref, origin string) string {
	t.Helper()
	item, err := f.Incident.RegisterLot(context.Background(), incident.LotInput{IncidentID: incidentID, ExternalRef: ref, Origin: origin, ActorID: f.UserID, RequestID: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	return item.ID
}
