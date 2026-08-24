package query

import (
	"context"
	"encoding/csv"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"io"
	"strconv"
)

type IncidentExporter struct{ Service *Service }

func NewIncidentExporter(service *Service) *IncidentExporter {
	return &IncidentExporter{Service: service}
}
func (e *IncidentExporter) CSV(ctx context.Context, organizationID string, dst io.Writer) error {
	page, err := e.Service.RiskQueue(ctx, organizationID, "", 1000, 0)
	if err != nil {
		return err
	}
	writer := csv.NewWriter(dst)
	if err := writer.Write([]string{"incident_id", "title", "severity", "conclusion", "positive_samples", "open_targets"}); err != nil {
		return err
	}
	for _, row := range page.Items {
		if err := writer.Write([]string{row.IncidentID, row.Title, row.Severity, row.Conclusion, strconv.Itoa(row.PositiveSamples), strconv.Itoa(row.OpenTargets)}); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}
func (e *IncidentExporter) Page(ctx context.Context, organizationID string, limit, offset int) (domain.Page[RiskRow], error) {
	return e.Service.RiskQueue(ctx, organizationID, "", limit, offset)
}
