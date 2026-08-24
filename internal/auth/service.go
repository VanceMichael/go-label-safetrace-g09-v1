package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Service struct {
	DB         *sqlite.DB
	SessionTTL time.Duration
	Now        func() time.Time
}

func New(db *sqlite.DB, ttl time.Duration) *Service {
	return &Service{DB: db, SessionTTL: ttl, Now: time.Now}
}

type LoginResult struct {
	User      domain.User
	Token     string
	ExpiresAt time.Time
}

func (s *Service) Login(ctx context.Context, email, password string) (LoginResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		return LoginResult{}, domain.ErrUnauthorized
	}
	var user domain.User
	var hash string
	var active int
	var created string
	err := s.DB.QueryRowContext(ctx, `SELECT id,organization_id,email,password_hash,role,active,created_at FROM users WHERE email=?`, email).Scan(&user.ID, &user.OrganizationID, &user.Email, &hash, &user.Role, &active, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return LoginResult{}, domain.ErrUnauthorized
	}
	if err != nil {
		return LoginResult{}, fmt.Errorf("load user: %w", err)
	}
	if active == 0 || !checkPassword(hash, password) {
		return LoginResult{}, domain.ErrUnauthorized
	}
	user.Active = true
	user.CreatedAt = sqlite.TimeOrZero(created)
	token := domain.NewID("st")
	expires := s.Now().UTC().Add(s.SessionTTL)
	sessionID := domain.NewID("sess")
	if err := s.DB.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO sessions(id,user_id,token_hash,expires_at,created_at) VALUES(?,?,?,?,?)`, sessionID, user.ID, hashToken(token), sqlite.FormatTime(expires), sqlite.FormatTime(s.Now())); err != nil {
			return fmt.Errorf("create session: %w", err)
		}
		return insertAudit(ctx, tx, user.OrganizationID, user.ID, "user", user.ID, "login", "success", "login", "session created")
	}); err != nil {
		return LoginResult{}, err
	}
	return LoginResult{User: user, Token: token, ExpiresAt: expires}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (domain.User, error) {
	if token == "" {
		return domain.User{}, domain.ErrUnauthorized
	}
	var user domain.User
	var userActive int
	var created, expires string
	var revoked sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT u.id,u.organization_id,u.email,u.role,u.active,u.created_at,s.expires_at,s.revoked_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?`, hashToken(token)).Scan(&user.ID, &user.OrganizationID, &user.Email, &user.Role, &userActive, &created, &expires, &revoked)
	if err != nil || userActive == 0 || revoked.Valid || !sqlite.TimeOrZero(expires).After(s.Now()) {
		return domain.User{}, domain.ErrUnauthorized
	}
	user.Active = true
	user.CreatedAt = sqlite.TimeOrZero(created)
	return user, nil
}

func (s *Service) Logout(ctx context.Context, user domain.User, token, requestID string) error {
	if token == "" || user.ID == "" {
		return domain.ErrUnauthorized
	}
	return s.DB.Tx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE sessions SET revoked_at=? WHERE token_hash=? AND revoked_at IS NULL`, sqlite.FormatTime(s.Now()), hashToken(token))
		if err != nil {
			return fmt.Errorf("revoke session: %w", err)
		}
		count, _ := result.RowsAffected()
		if count == 0 {
			return domain.ErrUnauthorized
		}
		return insertAudit(ctx, tx, user.OrganizationID, user.ID, "session", token, "logout", "success", requestID, "session revoked")
	})
}

func CreateUser(ctx context.Context, db *sqlite.DB, orgID, email, password string, role domain.Role) (domain.User, error) {
	if err := domain.Require(email, "email"); err != nil {
		return domain.User{}, err
	}
	if err := domain.Require(password, "password"); err != nil {
		return domain.User{}, err
	}
	u := domain.User{ID: domain.NewID("usr"), OrganizationID: orgID, Email: strings.ToLower(email), Role: string(role), Active: true, CreatedAt: time.Now().UTC()}
	_, err := db.ExecContext(ctx, `INSERT INTO users(id,organization_id,email,password_hash,role,active,created_at) VALUES(?,?,?,?,?,?,?)`, u.ID, u.OrganizationID, u.Email, hashPassword(password), u.Role, 1, sqlite.FormatTime(u.CreatedAt))
	if sqlite.IsConstraint(err) {
		return domain.User{}, domain.ErrAlreadyExists
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("create user: %w", err)
	}
	return u, nil
}

func Bootstrap(ctx context.Context, db *sqlite.DB, email, password string) error {
	var count int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM organizations").Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	orgID := domain.NewID("org")
	now := time.Now().UTC()
	if err := db.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO organizations(id,name,kind,active,created_at) VALUES(?,?,?,?,?)`, orgID, "SafeTrace Central Regulatory Office", "regulator", 1, sqlite.FormatTime(now)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO users(id,organization_id,email,password_hash,role,active,created_at) VALUES(?,?,?,?,?,?,?)`, domain.NewID("usr"), orgID, strings.ToLower(email), hashPassword(password), string(domain.RoleRegulator), 1, sqlite.FormatTime(now))
		return err
	}); err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	return nil
}

func hashPassword(password string) string {
	sum := sha256.Sum256([]byte("safetrace-password-v1:" + password))
	return hex.EncodeToString(sum[:])
}
func checkPassword(encoded, password string) bool {
	expected := hashPassword(password)
	return subtle.ConstantTimeCompare([]byte(encoded), []byte(expected)) == 1
}
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func insertAudit(ctx context.Context, tx *sql.Tx, orgID, actorID, objectType, objectID, action, result, requestID, detail string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_events(id,organization_id,actor_id,object_type,object_id,action,result,request_id,detail,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, domain.NewID("aud"), orgID, actorID, objectType, objectID, action, result, requestID, detail, sqlite.FormatTime(time.Now().UTC()))
	return err
}
