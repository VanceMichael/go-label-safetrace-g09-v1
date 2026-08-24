package domain

import "testing"

func TestIncidentStateTransitions(t *testing.T) {
	cases := []struct {
		name     string
		from, to IncidentStatus
		ok       bool
	}{{"investigating to contained", IncidentInvestigating, IncidentContained, true}, {"investigating to closed", IncidentInvestigating, IncidentClosed, true}, {"contained to closed", IncidentContained, IncidentClosed, true}, {"closed to investigating", IncidentClosed, IncidentInvestigating, false}, {"closed to contained", IncidentClosed, IncidentContained, false}, {"contained to investigating", IncidentContained, IncidentInvestigating, false}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.from.CanMoveTo(tc.to); got != tc.ok {
				t.Fatalf("transition %s -> %s = %v, want %v", tc.from, tc.to, got, tc.ok)
			}
		})
	}
}
func TestLotStateTransitions(t *testing.T) {
	if !LotSuspect.CanMoveTo(LotHeld) {
		t.Fatal("suspect lot should be holdable")
	}
	if !LotHeld.CanMoveTo(LotDisposed) {
		t.Fatal("held lot should be disposable")
	}
	if LotDisposed.CanMoveTo(LotHeld) {
		t.Fatal("disposed lot must be terminal")
	}
	if LotReleased.CanMoveTo(LotDisposed) {
		t.Fatal("released lot must be terminal")
	}
}
func TestSampleStateTransitions(t *testing.T) {
	if !SampleCollected.CanMoveTo(SampleSealed) {
		t.Fatal("collected sample should be sealable")
	}
	if !SampleSealed.CanMoveTo(SampleSent) {
		t.Fatal("sealed sample should be sendable")
	}
	if !SampleSent.CanMoveTo(SampleConcluded) {
		t.Fatal("sent sample should be concludable")
	}
	if SampleConcluded.CanMoveTo(SampleSent) {
		t.Fatal("concluded sample must be terminal")
	}
}
func TestRecallStateTransitions(t *testing.T) {
	if !RecallDraft.CanMoveTo(RecallPublished) {
		t.Fatal("draft recall should publish")
	}
	if !RecallPublished.CanMoveTo(RecallResolving) {
		t.Fatal("published recall should resolve")
	}
	if !RecallResolving.CanMoveTo(RecallClosed) {
		t.Fatal("resolving recall should close")
	}
	if RecallClosed.CanMoveTo(RecallDraft) {
		t.Fatal("closed recall must be terminal")
	}
}
func TestTargetStateTransitions(t *testing.T) {
	if !TargetPending.CanMoveTo(TargetClaimed) {
		t.Fatal("pending target should claim")
	}
	if !TargetClaimed.CanMoveTo(TargetResolved) {
		t.Fatal("claimed target should resolve")
	}
	if !TargetPending.CanMoveTo(TargetReleased) {
		t.Fatal("pending target should release")
	}
	if TargetResolved.CanMoveTo(TargetClaimed) {
		t.Fatal("resolved target must be terminal")
	}
}
func TestTransferStateTransitions(t *testing.T) {
	if !TransferProposed.CanMoveTo(TransferClaimed) {
		t.Fatal("proposed transfer should claim")
	}
	if !TransferClaimed.CanMoveTo(TransferAccepted) {
		t.Fatal("claimed transfer should accept")
	}
	if !TransferProposed.CanMoveTo(TransferCancelled) {
		t.Fatal("proposed transfer should cancel")
	}
	if TransferAccepted.CanMoveTo(TransferCancelled) {
		t.Fatal("accepted transfer must be terminal")
	}
}
func TestRoleCapabilities(t *testing.T) {
	if !RoleRegulator.Can("anything") {
		t.Fatal("regulator should administer")
	}
	if !RoleLaboratory.Can("sample.result") {
		t.Fatal("laboratory should submit results")
	}
	if RoleLaboratory.Can("recall.disposition") {
		t.Fatal("laboratory should not dispose recall targets")
	}
	if !RoleOperator.Can("recall.disposition") {
		t.Fatal("operator should dispose recall targets")
	}
	if RoleAuditor.Can("incident.create") {
		t.Fatal("auditor should not mutate incidents")
	}
}
func TestIncidentClosePreconditions(t *testing.T) {
	item := Incident{Status: IncidentContained}
	if item.CanClose(1, 0) {
		t.Fatal("open target should block close")
	}
	if item.CanClose(0, 1) {
		t.Fatal("pending sample should block close")
	}
	if !item.CanClose(0, 0) {
		t.Fatal("contained incident without blockers should close")
	}
}
func TestValidationHelpers(t *testing.T) {
	if !ValidRole("unknown") {
		t.Log("unknown role rejected")
	}
	if ValidRole("unknown") {
		t.Fatal("unknown role accepted")
	}
	if !ValidSeverity("critical") {
		t.Fatal("critical severity rejected")
	}
	if ValidSeverity("urgent") {
		t.Fatal("unknown severity accepted")
	}
	if !ValidEmail("not-an-email") {
		t.Log("invalid email rejected")
	}
	if ValidEmail("not-an-email") {
		t.Fatal("invalid email accepted")
	}
	if !ValidDigest("short") {
		t.Log("short digest rejected")
	}
	if ValidDigest("short") {
		t.Fatal("short digest accepted")
	}
}
