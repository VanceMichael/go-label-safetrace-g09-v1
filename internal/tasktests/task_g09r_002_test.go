package tasktests_test

import (
	"context"
	"errors"
	"testing"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/domain"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/incident"
	"github.com/VanceMichael/go-base-safetrace-g09/internal/testingutil"
)

func TestCanceledLotRegistrationLeavesNoLot(t *testing.T) {
	fixture := testingutil.Open(t)
	id := fixture.CreateIncident(t, "登记取消")
	ctx, cancel := context.WithCancel(context.Background()); cancel()
	_, err := fixture.Incident.RegisterLot(ctx, incident.LotInput{IncidentID: id, ExternalRef: "lot-r002", Origin: "康保收购点", ActorID: fixture.UserID, RequestID: "task-g09r-002"})
	if !errors.Is(err, context.Canceled) { t.Fatalf("canceled registration error = %v", err) }
	var count int
	if err := fixture.DB.QueryRow("SELECT COUNT(*) FROM lots WHERE external_ref=?", "lot-r002").Scan(&count); err != nil { t.Fatal(err) }
	if count != 0 { t.Fatalf("canceled registration persisted lot: %d", count) }
	_ = domain.ErrConflict
}
