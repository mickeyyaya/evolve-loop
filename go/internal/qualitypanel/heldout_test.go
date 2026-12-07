package qualitypanel

import "testing"

const (
	scopedDir        = "go/internal/foo"
	insideScopePath  = "go/internal/foo/foo_test.go"
	outsideScopePath = "go/acs/cycle9/predicates_test.go"
)

func heldCandidate(path string) AcceptanceCheck {
	return AcceptanceCheck{Path: path, Writer: "tdd", HandoffHash: "h1", AuditHash: "h1"}
}

func measureHeldOut(checks ...AcceptanceCheck) HeldOutShareResult {
	return MeasureHeldOutShare(HeldOutShareInput{
		Checks: checks, BuilderScope: []string{scopedDir},
		Window: "cycle", Source: "handoff-tdd-build.json", Cycle: 11,
	})
}

func TestHeldOutShare_ACheckWhoseHashChangedAfterHandoffIsNotHeldOut(t *testing.T) {
	t.Parallel()
	edited := heldCandidate(outsideScopePath)
	edited.AuditHash = "h2"
	res := measureHeldOut(heldCandidate("go/acs/cycle9/other_test.go"), edited)
	if res.Held != 1 || res.Total != 2 {
		t.Fatalf("held %d of %d, want 1 of 2", res.Held, res.Total)
	}
}

func TestHeldOutShare_ACheckInsideTheBuilderWriteScopeIsNotHeldOut(t *testing.T) {
	t.Parallel()
	res := measureHeldOut(heldCandidate(insideScopePath), heldCandidate(scopedDir))
	if res.Held != 0 || res.Total != 2 {
		t.Fatalf("held %d of %d, want 0 of 2", res.Held, res.Total)
	}
}

func TestHeldOutShare_ACheckWrittenByTheBuilderIsNotHeldOut(t *testing.T) {
	t.Parallel()
	own := heldCandidate(outsideScopePath)
	own.Writer = "build"
	res := measureHeldOut(own)
	if res.Held != 0 || res.Total != 1 {
		t.Fatalf("held %d of %d, want 0 of 1", res.Held, res.Total)
	}
}

func TestHeldOutShare_ACheckWithNoProvenOrNoRecordedFactIsNotHeldOut(t *testing.T) {
	t.Parallel()
	noWriter := heldCandidate(outsideScopePath)
	noWriter.Writer = ""
	noHandoffHash := heldCandidate(outsideScopePath)
	noHandoffHash.HandoffHash = ""
	noAuditHash := heldCandidate(outsideScopePath)
	noAuditHash.AuditHash = ""
	neitherHash := heldCandidate(outsideScopePath)
	neitherHash.HandoffHash, neitherHash.AuditHash = "", ""
	res := measureHeldOut(noWriter, noHandoffHash, noAuditHash, neitherHash)
	if res.Held != 0 || res.Total != 4 {
		t.Fatalf("held %d of %d, want 0 of 4", res.Held, res.Total)
	}
}

func TestHeldOutShare_AScopeNamesADirectoryNotAStringPrefix(t *testing.T) {
	t.Parallel()
	res := measureHeldOut(heldCandidate("go/internal/foobar/x_test.go"))
	if res.Held != 1 {
		t.Fatalf("a sibling directory with a shared name prefix is outside the scope; held %d, want 1", res.Held)
	}
}

func TestHeldOutShare_ADotDotPathIsJudgedByWhereItResolves(t *testing.T) {
	t.Parallel()
	escapesIn := heldCandidate("go/internal/bar/../foo/x_test.go")
	leavesOut := heldCandidate("go/internal/foo/../bar/x_test.go")
	res := measureHeldOut(escapesIn, leavesOut)
	if res.Held != 1 || res.Total != 2 {
		t.Fatalf("held %d of %d, want 1 of 2: only the path that resolves outside the scope is held out", res.Held, res.Total)
	}
}

func TestHeldOutShare_ATrailingSlashScopeEntryCoversItsDirectory(t *testing.T) {
	t.Parallel()
	res := MeasureHeldOutShare(HeldOutShareInput{
		Checks:       []AcceptanceCheck{heldCandidate(insideScopePath)},
		BuilderScope: []string{scopedDir + "/"},
	})
	if res.Held != 0 {
		t.Fatalf("held %d, want 0: the scope entry with a trailing slash covers its files", res.Held)
	}
}

func TestHeldOutShare_TheReadingIsTQ4WithAWilsonIntervalOverAllChecks(t *testing.T) {
	t.Parallel()
	edited := heldCandidate(outsideScopePath)
	edited.AuditHash = "h2"
	res := measureHeldOut(heldCandidate("go/acs/cycle9/a_test.go"), heldCandidate("go/acs/cycle9/b_test.go"), heldCandidate("go/acs/cycle9/c_test.go"), edited)
	want := Wilson(3, 4)
	r := res.TQ4
	if r.Index != "TQ4" || r.Method != MethodWilson95 || r.N != 4 || r.Interval != want || r.Window != "cycle" || r.Source != "handoff-tdd-build.json" || r.Cycle != 11 || r.Origin != "qualitypanel.MeasureHeldOutShare" {
		t.Fatalf("reading = %+v, want TQ4 Wilson(3, 4) = %+v over 4 checks", r, want)
	}
}

func TestHeldOutShare_NoChecksIsNoDataAndStaysInTheShadowStage(t *testing.T) {
	t.Parallel()
	res := MeasureHeldOutShare(HeldOutShareInput{})
	ix, ok := Lookup("TQ4")
	if !ok {
		t.Fatal("TQ4 is not registered")
	}
	if res.Held != 0 || res.Total != 0 || Judge(ix, res.TQ4) != StatusNoData {
		t.Fatalf("empty input gave %+v, status %s; want 0 of 0 and %s", res, Judge(ix, res.TQ4), StatusNoData)
	}
	if got := StageFor("TQ4", nil); got != StageShadow {
		t.Fatalf("TQ4 default stage = %s, want %s", got, StageShadow)
	}
}
