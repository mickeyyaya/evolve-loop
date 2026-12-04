package signalcenter

import "testing"

func TestRegistry_GCReviewCodesBelongToModuleGC(t *testing.T) {
	for _, c := range []Code{CodeGCReviewPass, CodeGCReviewFail} {
		owner, registered := IsRegistered(c)
		if !registered || owner != ModuleGC || !c.BelongsTo(ModuleGC) {
			t.Fatalf("owner = %q, registered = %v, want %s registered by %s", owner, registered, c, ModuleGC)
		}
		_, drift := Normalize(Event{Module: ModuleGC, Origin: "gccmd.runGCReview", Kind: KindHostSentinel, Severity: SeverityInfo, Code: c, Reason: "review"})
		if len(drift) != 0 {
			t.Fatalf("unexpected drift for %s: %+v", c, drift)
		}
	}
}
