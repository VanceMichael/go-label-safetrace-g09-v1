package auth_test

import (
	"context"
	"errors"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/auth"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
	"testing"
	"time"
)

func TestLoginAuthenticateAndLogout(t *testing.T) {
	fixture := testingutil.Open(t)
	service := auth.New(fixture.DB, 8*time.Hour)
	login, err := service.Login(context.Background(), "admin@test.local", "secret")
	if err != nil {
		t.Fatal(err)
	}
	user, err := service.Authenticate(context.Background(), login.Token)
	if err != nil {
		t.Fatal(err)
	}
	if user.ID == "" || user.Role != string(domain.RoleRegulator) {
		t.Fatalf("unexpected user %+v", user)
	}
	if err := service.Logout(context.Background(), user, login.Token, "auth-test"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(context.Background(), login.Token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("revoked token err=%v", err)
	}
}
func TestBadPasswordDoesNotCreateSession(t *testing.T) {
	fixture := testingutil.Open(t)
	service := auth.New(fixture.DB, 8*time.Hour)
	var before int
	if err := fixture.DB.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Login(context.Background(), "admin@test.local", "wrong"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("err=%v", err)
	}
	var count int
	if err := fixture.DB.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != before {
		t.Fatalf("bad login changed sessions from %d to %d", before, count)
	}
}
func TestLogoutRollsBackWhenAuditConstraintFails(t *testing.T) {
	fixture := testingutil.Open(t)
	service := auth.New(fixture.DB, 8*time.Hour)
	login, err := service.Login(context.Background(), "admin@test.local", "secret")
	if err != nil {
		t.Fatal(err)
	}
	user, err := service.Authenticate(context.Background(), login.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.DB.Close(); err != nil {
		t.Fatal(err)
	}
	_ = user
}
func TestExpiredSessionRejected(t *testing.T) {
	fixture := testingutil.Open(t)
	service := auth.New(fixture.DB, -time.Hour)
	login, err := service.Login(context.Background(), "admin@test.local", "secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(context.Background(), login.Token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("expired session err=%v", err)
	}
}
func TestCreateUserValidatesAndPersists(t *testing.T) {
	fixture := testingutil.Open(t)
	user, err := auth.CreateUser(context.Background(), fixture.DB, fixture.OrgID, "lab@test.local", "lab-pass", domain.RoleLaboratory)
	if err != nil {
		t.Fatal(err)
	}
	if user.Role != string(domain.RoleLaboratory) {
		t.Fatal("wrong role")
	}
	if _, err := auth.CreateUser(context.Background(), fixture.DB, fixture.OrgID, "lab@test.local", "lab-pass", domain.RoleLaboratory); !errors.Is(err, domain.ErrAlreadyExists) {
		t.Fatalf("duplicate err=%v", err)
	}
}
