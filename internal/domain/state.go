package domain

type IncidentStatus string

const (
	IncidentInvestigating IncidentStatus = "investigating"
	IncidentContained     IncidentStatus = "contained"
	IncidentClosed        IncidentStatus = "closed"
)

func (s IncidentStatus) CanMoveTo(next IncidentStatus) bool {
	switch s {
	case IncidentInvestigating:
		return next == IncidentContained || next == IncidentClosed
	case IncidentContained:
		return next == IncidentClosed
	default:
		return false
	}
}

type LotStatus string

const (
	LotSuspect  LotStatus = "suspect"
	LotHeld     LotStatus = "held"
	LotReleased LotStatus = "released"
	LotDisposed LotStatus = "disposed"
)

func (s LotStatus) CanMoveTo(next LotStatus) bool {
	switch s {
	case LotSuspect:
		return next == LotHeld || next == LotReleased
	case LotHeld:
		return next == LotDisposed || next == LotReleased
	default:
		return false
	}
}

type SampleStatus string

const (
	SampleCollected SampleStatus = "collected"
	SampleSealed    SampleStatus = "sealed"
	SampleSent      SampleStatus = "sent"
	SampleConcluded SampleStatus = "concluded"
)

func (s SampleStatus) CanMoveTo(next SampleStatus) bool {
	switch s {
	case SampleCollected:
		return next == SampleSealed
	case SampleSealed:
		return next == SampleSent
	case SampleSent:
		return next == SampleConcluded
	default:
		return false
	}
}

type RecallStatus string

const (
	RecallDraft     RecallStatus = "draft"
	RecallPublished RecallStatus = "published"
	RecallResolving RecallStatus = "resolving"
	RecallClosed    RecallStatus = "closed"
)

func (s RecallStatus) CanMoveTo(next RecallStatus) bool {
	switch s {
	case RecallDraft:
		return next == RecallPublished
	case RecallPublished:
		return next == RecallResolving
	case RecallResolving:
		return next == RecallClosed
	default:
		return false
	}
}

type TargetStatus string

const (
	TargetPending  TargetStatus = "pending"
	TargetClaimed  TargetStatus = "claimed"
	TargetResolved TargetStatus = "resolved"
	TargetReleased TargetStatus = "released"
)

func (s TargetStatus) CanMoveTo(next TargetStatus) bool {
	switch s {
	case TargetPending:
		return next == TargetClaimed || next == TargetReleased
	case TargetClaimed:
		return next == TargetResolved || next == TargetReleased
	default:
		return false
	}
}

type TransferStatus string

const (
	TransferProposed  TransferStatus = "proposed"
	TransferClaimed   TransferStatus = "claimed"
	TransferAccepted  TransferStatus = "accepted"
	TransferCancelled TransferStatus = "cancelled"
)

func (s TransferStatus) CanMoveTo(next TransferStatus) bool {
	switch s {
	case TransferProposed:
		return next == TransferClaimed || next == TransferCancelled
	case TransferClaimed:
		return next == TransferAccepted || next == TransferCancelled
	default:
		return false
	}
}

type Role string

const (
	RoleRegulator  Role = "regulator"
	RoleLaboratory Role = "laboratory"
	RoleOperator   Role = "operator"
	RoleAuditor    Role = "auditor"
)

func (r Role) Can(action string) bool {
	switch r {
	case RoleRegulator:
		return true
	case RoleLaboratory:
		return action == "sample.result" || action == "sample.read"
	case RoleOperator:
		return action == "recall.target.read" || action == "recall.disposition"
	case RoleAuditor:
		return action == "audit.read"
	}
	return false
}
