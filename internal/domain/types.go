package domain

import "time"

type Organization struct {
	ID, Name, Kind string
	Active         bool
	CreatedAt      time.Time
}
type User struct {
	ID, OrganizationID, Email, Role string
	Active                          bool
	CreatedAt                       time.Time
}
type Session struct {
	ID, UserID, TokenHash           string
	ExpiresAt, RevokedAt, CreatedAt time.Time
}
type Incident struct {
	ID, OrganizationID, Title string
	Status                    IncidentStatus
	Severity                  string
	Version                   int
	OpenedAt, ClosedAt        time.Time
}
type Lot struct {
	ID, IncidentID, ExternalRef, Origin string
	Status                              LotStatus
	Version                             int
	CreatedAt                           time.Time
}
type LotLink struct {
	ParentLotID, ChildLotID, Relation string
	CreatedAt                         time.Time
}
type Transfer struct {
	ID, IncidentID, LotID, FromOrgID, ToOrgID, OwnerID string
	Status                                             TransferStatus
	LeaseUntil                                         time.Time
	Version                                            int
	CreatedAt                                          time.Time
}
type Sample struct {
	ID, LotID, CollectedBy, EvidenceURI, EvidenceDigest string
	Status                                              SampleStatus
	Version                                             int
	CollectedAt, SealedAt                               time.Time
}
type LabResult struct {
	ID, SampleID, LaboratoryOrgID, Conclusion, Analyte, Unit, SignedBy string
	Value                                                              float64
	ReceivedAt                                                         time.Time
}
type RiskAssessment struct {
	ID, IncidentID, Conclusion, Rationale, PublishedBy string
	Version                                            int
	PublishedAt                                        time.Time
}
type Recall struct {
	ID, IncidentID, AssessmentID     string
	Status                           RecallStatus
	Version                          int
	CreatedAt, PublishedAt, ClosedAt time.Time
}
type RecallTarget struct {
	ID, RecallID, OrganizationID, LotID, OwnerID string
	Status                                       TargetStatus
	LeaseUntil, NotifiedAt, ResolvedAt           time.Time
	Version                                      int
}
type Disposition struct {
	ID, RecallTargetID, Action, ProofURI, ProofDigest, RecordedBy string
	RecordedAt                                                    time.Time
}
type AuditEvent struct {
	ID, OrganizationID, ActorID, ObjectType, ObjectID, Action, Result, RequestID, Detail string
	CreatedAt                                                                            time.Time
}
type OutboxEvent struct {
	ID, AggregateType, AggregateID, EventType, Payload, Status, LeaseOwner, LastError string
	Attempts                                                                          int
	AvailableAt, LeaseUntil, CreatedAt                                                time.Time
}
type Notification struct {
	ID, RecallTargetID, Channel, Status, LastError string
	Attempts                                       int
	NextAttemptAt, DeliveredAt                     time.Time
}

type IncidentSummary struct {
	Incident             Incident
	Lots                 int
	Samples              int
	PositiveResults      int
	OpenTargets          int
	PendingNotifications int
}
type Page[T any] struct {
	Items         []T
	Total         int
	Limit, Offset int
}

func (i Incident) CanClose(openTargets int, pendingSamples int) bool {
	return i.Status == IncidentContained && openTargets == 0 && pendingSamples == 0
}
