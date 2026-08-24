package domain

import "strings"

type InvariantViolation struct {
	Name   string
	Detail string
}

func (e InvariantViolation) Error() string {
	if e.Detail == "" {
		return "invariant violated: " + e.Name
	}
	return "invariant violated: " + e.Name + ": " + e.Detail
}

func CheckIncident(i Incident) error {
	if strings.TrimSpace(i.ID) == "" {
		return InvariantViolation{Name: "incident_id"}
	}
	if strings.TrimSpace(i.OrganizationID) == "" {
		return InvariantViolation{Name: "incident_organization"}
	}
	if i.Version < 1 {
		return InvariantViolation{Name: "incident_version"}
	}
	if i.Status == "" {
		return InvariantViolation{Name: "incident_status"}
	}
	return nil
}

func CheckLot(l Lot) error {
	if strings.TrimSpace(l.ID) == "" || strings.TrimSpace(l.IncidentID) == "" {
		return InvariantViolation{Name: "lot_identity"}
	}
	if strings.TrimSpace(l.ExternalRef) == "" {
		return InvariantViolation{Name: "lot_reference"}
	}
	if l.Version < 1 {
		return InvariantViolation{Name: "lot_version"}
	}
	return nil
}

func CheckSample(s Sample) error {
	if strings.TrimSpace(s.ID) == "" || strings.TrimSpace(s.LotID) == "" {
		return InvariantViolation{Name: "sample_identity"}
	}
	if strings.TrimSpace(s.EvidenceURI) == "" || len(s.EvidenceDigest) != 64 {
		return InvariantViolation{Name: "sample_evidence"}
	}
	if s.Status == SampleSealed && s.SealedAt.IsZero() {
		return InvariantViolation{Name: "sealed_timestamp"}
	}
	return nil
}

func CheckTarget(t RecallTarget) error {
	if strings.TrimSpace(t.ID) == "" || strings.TrimSpace(t.RecallID) == "" {
		return InvariantViolation{Name: "target_identity"}
	}
	if t.Status == TargetClaimed && strings.TrimSpace(t.OwnerID) == "" {
		return InvariantViolation{Name: "target_owner"}
	}
	if t.Version < 1 {
		return InvariantViolation{Name: "target_version"}
	}
	return nil
}
