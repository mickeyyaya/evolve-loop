package incidentkb_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

const (
	actionRetroID    = "2026-11-29-wave-194-retrospective"
	existingGuard    = "TestFixtureGuardThatExists"
	missingGuard     = "TestFixtureGuardNobodyWrote"
	engineerAction   = "  - {id: A1, cause: C1, tier: engineer, guard: " + existingGuard + ", owner: lane, item: fixture-item, pr: 0, priority: P1, done: \"the guard is green\", expires: \"\", paired_with: \"\", state: open}\n"
	validWeakAction  = "  - {id: A2, cause: C1, tier: administrative, guard: \"\", owner: console, item: fixture-item, pr: 0, priority: P2, done: \"the rule is read\", expires: \"2026-12-31\", paired_with: A1, state: open}\n"
	causeRuledOutDoc = "    ruled_out: [{alt: \"disk was full\", ev: src-02}]\n"
)

func actionRetroDoc(status, actions string) string {
	body := strings.Replace(sampleCauseDoc("hypothesis", causeRuledOutDoc, ""), "status: scoped", "status: "+status, 1)
	body = strings.Replace(body, "---\n\n# wave", "actions:\n"+actions+"---\n\n# wave", 1)
	if actions == "" {
		body = strings.Replace(body, "actions:\n---", "actions: []\n---", 1)
	}
	return body
}

func actionProblems(t *testing.T, doc string, guards ...string) []string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, filepath.FromSlash(incidentkb.RelDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, actionRetroID+".md"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	resolver := incidentkb.Resolver{Test: func(name string) bool {
		for _, g := range guards {
			if g == name {
				return true
			}
		}
		return false
	}}
	report, err := incidentkb.CheckAllWith(root, resolver)
	if err != nil {
		t.Fatalf("CheckAllWith: %v", err)
	}
	if len(report.Records) != 1 || report.Records[0] != actionRetroID {
		t.Fatalf("the retrospective is not a checked record: %v", report)
	}
	return report.Problems[actionRetroID]
}

func TestCheck_ACauseWithOnlyAdministrativeActionsFails(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"actions-filed", "restart-gated", "verified", "closed"} {
		if probs := actionProblems(t, actionRetroDoc(status, ""), existingGuard); !anyContains(probs, "C1") || !anyContains(probs, "weak-cause") {
			t.Errorf("status %s, cause with no action: got %v, want weak-cause problem naming C1", status, probs)
		}
	}

	administrativeOnly := "  - {id: A1, cause: C1, tier: administrative, guard: \"\", owner: console, item: fixture-item, pr: 0, priority: P2, done: \"the rule is read\", expires: \"2026-12-31\", paired_with: A2, state: open}\n" +
		"  - {id: A2, cause: C1, tier: weakest, guard: \"\", owner: console, item: fixture-item, pr: 0, priority: P3, done: \"the training ran\", expires: \"2026-12-31\", paired_with: A1, state: open}\n"
	probs := actionProblems(t, actionRetroDoc("actions-filed", administrativeOnly), existingGuard)
	if !anyContains(probs, "weak-cause") || !anyContains(probs, "C1") {
		t.Errorf("cause with administrative and weakest actions only: got %v, want weak-cause problem naming C1", probs)
	}

	otherCauseEngineer := strings.Replace(engineerAction, "cause: C1", "cause: C9", 1)
	if probs := actionProblems(t, actionRetroDoc("actions-filed", otherCauseEngineer), existingGuard); !anyContains(probs, "weak-cause") {
		t.Errorf("engineer action filed against another cause: got %v, want weak-cause problem for C1", probs)
	}

	badTier := strings.Replace(engineerAction, "tier: engineer", "tier: heroic", 1)
	if probs := actionProblems(t, actionRetroDoc("actions-filed", badTier), existingGuard); !anyContains(probs, "A1") || !anyContains(probs, "tier") {
		t.Errorf("unknown tier: got %v, want problem naming A1 and tier", probs)
	}

	for _, tier := range []string{"eliminate", "substitute", "engineer"} {
		strong := strings.Replace(engineerAction, "tier: engineer", "tier: "+tier, 1)
		if probs := actionProblems(t, actionRetroDoc("actions-filed", strong), existingGuard); len(probs) != 0 {
			t.Errorf("tier %s with an existing guard: got %v, want none", tier, probs)
		}
	}

	for _, status := range []string{"scoped", "timeline-frozen", "analyzed"} {
		if probs := actionProblems(t, actionRetroDoc(status, "")); len(probs) != 0 {
			t.Errorf("status %s before the actions are filed: got %v, want none", status, probs)
		}
	}
}

func TestCheck_AnEngineerActionNamesAGuardThatExists(t *testing.T) {
	t.Parallel()
	if probs := actionProblems(t, actionRetroDoc("actions-filed", engineerAction), existingGuard); len(probs) != 0 {
		t.Errorf("engineer action with a guard that resolves: got %v, want none", probs)
	}

	unresolved := strings.Replace(engineerAction, existingGuard, missingGuard, 1)
	probs := actionProblems(t, actionRetroDoc("actions-filed", unresolved), existingGuard)
	if !anyContains(probs, incidentkb.CodeUnknownTest+": "+missingGuard) {
		t.Errorf("guard no test defines: got %v, want %s problem naming %s", probs, incidentkb.CodeUnknownTest, missingGuard)
	}

	noGuard := strings.Replace(engineerAction, "guard: "+existingGuard, "guard: \"\"", 1)
	probs = actionProblems(t, actionRetroDoc("actions-filed", noGuard), existingGuard)
	if !anyContains(probs, "no-guard") || !anyContains(probs, "A1") {
		t.Errorf("engineer action with no guard: got %v, want no-guard problem naming A1", probs)
	}

	ruleGuard := strings.Replace(engineerAction, "guard: "+existingGuard, "guard: code-zero-comments", 1)
	if probs := actionProblems(t, actionRetroDoc("actions-filed", ruleGuard), existingGuard); len(probs) != 0 {
		t.Errorf("engineer action that names a rule: got %v, want none", probs)
	}

	for _, tier := range []string{"eliminate", "substitute"} {
		strongNoGuard := strings.Replace(noGuard, "tier: engineer", "tier: "+tier, 1)
		if probs := actionProblems(t, actionRetroDoc("actions-filed", strongNoGuard), existingGuard); !anyContains(probs, "no-guard") {
			t.Errorf("tier %s with no guard: got %v, want no-guard problem", tier, probs)
		}
	}
}

func TestCheck_AnAdministrativeActionNeedsAnExpiryAndAPair(t *testing.T) {
	t.Parallel()
	if probs := actionProblems(t, actionRetroDoc("actions-filed", engineerAction+validWeakAction), existingGuard); len(probs) != 0 {
		t.Errorf("administrative action with an expiry and an engineer pair: got %v, want none", probs)
	}

	cases := []struct {
		name, mutate, with, want string
	}{
		{"no expiry", "expires: \"2026-12-31\"", "expires: \"\"", "expires"},
		{"an expiry that is not a date", "expires: \"2026-12-31\"", "expires: soon", "expires"},
		{"no pair", "paired_with: A1", "paired_with: \"\"", "paired_with"},
		{"a pair that does not exist", "paired_with: A1", "paired_with: A9", "paired_with"},
		{"a pair that is itself", "paired_with: A1", "paired_with: A2", "paired_with"},
	}
	for _, c := range cases {
		weak := strings.Replace(validWeakAction, c.mutate, c.with, 1)
		probs := actionProblems(t, actionRetroDoc("actions-filed", engineerAction+weak), existingGuard)
		if !anyContains(probs, "unbounded-weak-action") || !anyContains(probs, "A2") || !anyContains(probs, c.want) {
			t.Errorf("%s: got %v, want unbounded-weak-action problem naming A2 and %s", c.name, probs, c.want)
		}
	}

	pairedWithWeak := validWeakAction + strings.Replace(strings.Replace(validWeakAction, "id: A2", "id: A3", 1), "paired_with: A1", "paired_with: A2", 1)
	probs := actionProblems(t, actionRetroDoc("actions-filed", engineerAction+pairedWithWeak), existingGuard)
	if !anyContains(probs, "A3") || !anyContains(probs, "paired_with") {
		t.Errorf("pair that is another weak action: got %v, want problem naming A3 and paired_with", probs)
	}

	weakestAction := strings.Replace(validWeakAction, "tier: administrative", "tier: weakest", 1)
	noExpiry := strings.Replace(weakestAction, "expires: \"2026-12-31\"", "expires: \"\"", 1)
	if probs := actionProblems(t, actionRetroDoc("actions-filed", engineerAction+noExpiry), existingGuard); !anyContains(probs, "unbounded-weak-action") {
		t.Errorf("weakest action with no expiry: got %v, want unbounded-weak-action problem", probs)
	}
	if probs := actionProblems(t, actionRetroDoc("actions-filed", engineerAction+weakestAction), existingGuard); len(probs) != 0 {
		t.Errorf("weakest action with an expiry and a pair: got %v, want none", probs)
	}
}
