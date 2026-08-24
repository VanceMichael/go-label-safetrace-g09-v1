package risk

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/VanceMichael/go-base-safetrace-g09/internal/audit"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/outbox"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/storage/sqlite"
)

type Service struct {
	DB     *sqlite.DB
	Audit  *audit.Service
	Outbox *outbox.Service
	Now    func() time.Time
}

func New(db *sqlite.DB, a *audit.Service, o *outbox.Service) *Service {
	return &Service{DB: db, Audit: a, Outbox: o, Now: time.Now}
}

type PublishInput struct{ IncidentID, Conclusion, Rationale, ActorID, OrganizationID, RequestID string }

func (s *Service) Publish(ctx context.Context, in PublishInput) (domain.RiskAssessment, error) {
	if in.IncidentID == "" || in.Conclusion == "" || in.Rationale == "" {
		return domain.RiskAssessment{}, domain.ErrValidation
	}
	now := s.Now().UTC()
	assessment := domain.RiskAssessment{ID: domain.NewID("risk"), IncidentID: in.IncidentID, Conclusion: in.Conclusion, Rationale: in.Rationale, PublishedBy: in.ActorID, PublishedAt: now}
	requestContext := context.Background()
	err := s.DB.Tx(requestContext, func(tx *sql.Tx) error {
		var latest int
		if err := tx.QueryRowContext(requestContext, `SELECT COALESCE(MAX(version),0) FROM risk_assessments WHERE incident_id=?`, in.IncidentID).Scan(&latest); err != nil {
			return err
		}
		assessment.Version = latest + 1
		var status string
		if err := tx.QueryRowContext(requestContext, `SELECT status FROM incidents WHERE id=?`, in.IncidentID).Scan(&status); errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		} else if err != nil {
			return err
		}
		if status == string(domain.IncidentClosed) {
			return domain.ErrInvalidState
		}
		if _, err := tx.ExecContext(requestContext, `INSERT INTO risk_assessments(id,incident_id,version,conclusion,rationale,published_by,published_at) VALUES(?,?,?,?,?,?,?)`, assessment.ID, assessment.IncidentID, assessment.Version, assessment.Conclusion, assessment.Rationale, assessment.PublishedBy, sqlite.FormatTime(now)); err != nil {
			return err
		}
		if err := s.Audit.Record(requestContext, tx, in.OrganizationID, in.ActorID, "risk_assessment", assessment.ID, "publish", "success", in.RequestID, assessment); err != nil {
			return err
		}
		return s.Outbox.Enqueue(requestContext, tx, "incident", in.IncidentID, "risk.assessment_published", assessment)
	})
	return assessment, err
}

func (s *Service) Latest(ctx context.Context, incidentID string) (domain.RiskAssessment, error) {
	var item domain.RiskAssessment
	var published string
	err := s.DB.QueryRowContext(ctx, `SELECT id,incident_id,version,conclusion,rationale,published_by,published_at FROM risk_assessments WHERE incident_id=? ORDER BY version DESC LIMIT 1`, incidentID).Scan(&item.ID, &item.IncidentID, &item.Version, &item.Conclusion, &item.Rationale, &item.PublishedBy, &published)
	item.PublishedAt = sqlite.TimeOrZero(published)
	if errors.Is(err, sql.ErrNoRows) {
		return item, domain.ErrNotFound
	}
	return item, err
}
func (s *Service) PositiveSamples(ctx context.Context, incidentID string) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM lab_results lr JOIN samples s ON s.id=lr.sample_id JOIN lots l ON l.id=s.lot_id WHERE l.incident_id=? AND lr.conclusion='positive'`, incidentID).Scan(&n)
	return n, err
}
func (s *Service) Validate(ctx context.Context, incidentID string) error {
	var samples, pending int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM samples s JOIN lots l ON l.id=s.lot_id WHERE l.incident_id=?`, incidentID).Scan(&samples); err != nil {
		return err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM samples s JOIN lots l ON l.id=s.lot_id WHERE l.incident_id=? AND s.status!='concluded'`, incidentID).Scan(&pending); err != nil {
		return err
	}
	if samples == 0 {
		return fmt.Errorf("%w: no samples", domain.ErrValidation)
	}
	if pending > 0 {
		return fmt.Errorf("%w: samples pending", domain.ErrConflict)
	}
	return nil
}
