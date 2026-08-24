package query

import (
	"context"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"strings"
	"time"
)

type IncidentFilter struct {
	Status, Severity, Title   string
	OpenedAfter, OpenedBefore time.Time
	Limit, Offset             int
}

func normalizeIncidentFilter(filter IncidentFilter) IncidentFilter {
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	filter.Status = strings.TrimSpace(filter.Status)
	filter.Severity = strings.TrimSpace(filter.Severity)
	return filter
}
func (s *Service) ValidateFilter(filter IncidentFilter) error {
	filter = normalizeIncidentFilter(filter)
	if filter.Status != "" && !domain.IncidentStatus(filter.Status).CanMoveTo(domain.IncidentStatus(filter.Status)) {
		return domain.ErrValidation
	}
	if !filter.OpenedAfter.IsZero() && !filter.OpenedBefore.IsZero() && !filter.OpenedBefore.After(filter.OpenedAfter) {
		return domain.ErrValidation
	}
	return nil
}
func (s *Service) FilterSummary(ctx context.Context, organizationID string, filter IncidentFilter) (map[string]int, error) {
	if err := s.ValidateFilter(filter); err != nil {
		return nil, err
	}
	counts, err := s.CountByStatus(ctx, organizationID)
	if err != nil {
		return nil, err
	}
	result := map[string]int{}
	for key, value := range counts {
		if filter.Status == "" || key == filter.Status {
			result[key] = value
		}
	}
	return result, nil
}
