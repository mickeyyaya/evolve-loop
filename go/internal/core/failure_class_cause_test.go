package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/dispositionrouter"
)

const (
	alphaCauseLine = "sizeratchet: alphaFunction grew to 82 lines > allowance 81"
	betaCauseLine  = "sizeratchet: betaFunction grew to 91 lines > allowance 90"
	gammaCauseLine = "sizeratchet: gammaFunction grew to 77 lines > allowance 76"
)

func floorReasonWith(causeLine string) string {
	return "build handoff floor: 1 deterministic check failure(s) — fix these exactly before handoff:\n  " + causeLine + "\n  shrink the function back to its base size"
}

type causeCycle struct {
	cycle   int
	phase   string
	reason  string
	layer   string
	routing string
}

func sealCauseCycle(t *testing.T, root string, c causeCycle) FailureDigest {
	t.Helper()
	ws := filepath.Join(root, ".evolve", "runs", "cycle-"+itoa(c.cycle))
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	writeJSON(t, ws, "audit-fail-reason.json", map[string]any{"schema_version": 1, "phase": c.phase, "reasons": []string{c.reason}})
	digest, err := AssembleFailureDigest(c.cycle, ws, nil)
	if err != nil {
		t.Fatalf("AssembleFailureDigest(%d): %v", c.cycle, err)
	}
	d := validDisposition()
	d["cycle"], d["fingerprint"], d["recurrence"], d["routing"] = c.cycle, digest.Fingerprint, digest.Recurrence, c.routing
	d["root_cause"] = map[string]any{"layer": c.layer, "summary": "the failure repeats"}
	writeJSON(t, ws, "disposition.json", d)
	if err := (&Orchestrator{now: classClock}).finalizeRetroCompletion(ws); err != nil {
		t.Fatalf("finalizeRetroCompletion(%d): %v", c.cycle, err)
	}
	return readClassRecord(t, root, c.cycle)
}

func removeRunDir(t *testing.T, root string, cycle int) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(root, ".evolve", "runs", "cycle-"+itoa(cycle))); err != nil {
		t.Fatal(err)
	}
}

func itemNaming(items []filedClassItem, text string) []filedClassItem {
	var out []filedClassItem
	for _, it := range items {
		if strings.Contains(it.Summary, text) {
			out = append(out, it)
		}
	}
	return out
}

func requireItemCarriesCause(t *testing.T, items []filedClassItem, causeLine string, others ...string) filedClassItem {
	t.Helper()
	owners := itemNaming(items, causeLine)
	if len(owners) != 1 {
		t.Fatalf("%d items carry the error line %q, want exactly 1; items: %+v", len(owners), causeLine, items)
	}
	it := owners[0]
	if !strings.Contains(it.Summary, composedFloorCheckName) {
		t.Errorf("item %s summary lacks the failing check name %q:\n%s", it.ID, composedFloorCheckName, it.Summary)
	}
	for _, other := range others {
		if strings.Contains(it.Summary, other) {
			t.Errorf("item %s mixes in the cause of another fingerprint %q:\n%s", it.ID, other, it.Summary)
		}
	}
	return it
}

func TestFailureClassCause_TwoFingerprintsOfOneClassFileTwoItemsEachWithItsChecksAndErrorLines(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a := sealCauseCycle(t, root, causeCycle{3101, "build", floorReasonWith(alphaCauseLine), "pipeline-code", "console"})
	b := sealCauseCycle(t, root, causeCycle{3102, "build", floorReasonWith(betaCauseLine), "pipeline-code", "console"})
	if a.ClassFingerprint == "" || a.ClassFingerprint != b.ClassFingerprint || a.Fingerprint == b.Fingerprint {
		t.Fatalf("fixture drifted: classes %q %q, fingerprints %q %q; want one class and two fingerprints", a.ClassFingerprint, b.ClassFingerprint, a.Fingerprint, b.Fingerprint)
	}
	if a.ClassRoute != dispositionrouter.RouteConsole || b.ClassRoute != dispositionrouter.RouteConsole {
		t.Fatalf("fixture drifted: routes %q %q; want console for both", a.ClassRoute, b.ClassRoute)
	}

	applyClassBoundary(t, root, 3102)

	items := itemsOfClass(filedClassItems(t, root), a.ClassFingerprint)
	if len(items) != 2 {
		t.Fatalf("the class filed %d items, want 2 (one per fingerprint): %+v", len(items), items)
	}
	alpha := requireItemCarriesCause(t, items, alphaCauseLine, betaCauseLine)
	beta := requireItemCarriesCause(t, items, betaCauseLine, alphaCauseLine)
	if alpha.ID == beta.ID || alpha.Path == beta.Path {
		t.Errorf("both fingerprints share item %s at %s; want two distinct items", alpha.ID, alpha.Path)
	}
}

func TestFailureClassCause_AnItemFiledAfterTheRunDirsAreRemovedStillCarriesTheCauseText(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	first := sealCauseCycle(t, root, causeCycle{3201, "build", floorReasonWith(alphaCauseLine), "pipeline-code", "inbox"})
	sealCauseCycle(t, root, causeCycle{3202, "build", floorReasonWith(betaCauseLine), "pipeline-code", "inbox"})
	removeRunDir(t, root, 3201)
	removeRunDir(t, root, 3202)
	third := sealCauseCycle(t, root, causeCycle{3203, "build", floorReasonWith(gammaCauseLine), "pipeline-code", "inbox"})
	if third.ClassFingerprint != first.ClassFingerprint || third.ClassRoute != dispositionrouter.RouteConsole {
		t.Fatalf("fixture drifted: class %q route %q; want the shared class on the console floor", third.ClassFingerprint, third.ClassRoute)
	}
	removeRunDir(t, root, 3203)

	applyClassBoundary(t, root, 3203)

	items := itemsOfClass(filedClassItems(t, root), first.ClassFingerprint)
	if len(items) != 3 {
		t.Fatalf("the class filed %d items, want 3 (one per fingerprint): %+v", len(items), items)
	}
	requireItemCarriesCause(t, items, alphaCauseLine, betaCauseLine, gammaCauseLine)
	requireItemCarriesCause(t, items, betaCauseLine, alphaCauseLine, gammaCauseLine)
	requireItemCarriesCause(t, items, gammaCauseLine, alphaCauseLine, betaCauseLine)
}

func TestFailureClassCause_ACauseFreeFirstFailureFilesNoItem(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	causeFree := abnormalEpilogueReason("build")

	d := sealCauseCycle(t, root, causeCycle{3301, "build", causeFree, "infra", "console"})

	if d.ClassRecurrence != 1 || d.ClassRoute != dispositionrouter.RouteConsole || len(d.Checks) != 0 {
		t.Fatalf("fixture drifted: recurrence %d route %q checks %v; want 1, console and no checks", d.ClassRecurrence, d.ClassRoute, d.Checks)
	}
	pending := dispositionrouter.PendingActionsPath(filepath.Join(root, ".evolve", "escalations"))
	if intents, err := dispositionrouter.LoadIntents(pending); err != nil || len(intents) != 0 {
		t.Errorf("staged intents = %+v, %v; want none for a recurrence-1 class with no readable cause", intents, err)
	}
	applyClassBoundary(t, root, 3301)
	if items := itemsOfClass(filedClassItems(t, root), d.ClassFingerprint); len(items) != 0 {
		t.Errorf("filed %d items for a recurrence-1 class with no readable cause, want none: %+v", len(items), items)
	}
}

func TestFailureClassCause_ACauseFreeClassStillFilesOnceItRecursToTheFloor(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	causeFree := abnormalEpilogueReason("build")
	var last FailureDigest
	for _, c := range []int{3401, 3402, 3403} {
		last = sealCauseCycle(t, root, causeCycle{c, "build", causeFree, "infra", "inbox"})
	}
	if last.ClassRecurrence != 3 || last.ClassRoute != dispositionrouter.RouteConsole {
		t.Fatalf("fixture drifted: recurrence %d route %q; want 3 and console", last.ClassRecurrence, last.ClassRoute)
	}

	applyClassBoundary(t, root, 3403)

	if items := itemsOfClass(filedClassItems(t, root), last.ClassFingerprint); len(items) != 1 {
		t.Errorf("filed %d items for the recurrence-3 class, want 1: %+v", len(items), items)
	}
}
