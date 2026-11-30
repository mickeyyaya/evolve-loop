package qualityindex

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestCriterionIDs_AreTheClosedGateSetInTableOrder(t *testing.T) {
	t.Parallel()
	want := []string{
		"G-ACCEPT.<task>.<n>", "G-ACCEPT.<task>.eval", "G-EVAL", "G-ACS", "G-PRED", "G-GOAL", "G-GATE",
		"G-SCOPE", "G-DISPO", "G-CONST", "G-EXPL", "G-DOCS", "G-COMMENT", "G-SIZE",
	}
	if got := CriterionIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("CriterionIDs() = %v, want %v", got, want)
	}
}

func TestCriterionIDs_ReturnsACopy(t *testing.T) {
	t.Parallel()
	first := CriterionIDs()
	first[0] = "tampered"
	if CriterionIDs()[0] == "tampered" {
		t.Fatal("a caller changed the criterion vocabulary through the returned slice")
	}
}

func TestCriterionRows_VerifierDimensionAndNeverNA(t *testing.T) {
	t.Parallel()
	cases := []struct {
		id        string
		verifier  Verifier
		dimension string
		never     bool
	}{
		{"G-ACCEPT.<task>.<n>", VerifierAudit, "correctness", true},
		{"G-ACCEPT.<task>.eval", VerifierAudit, "correctness", false},
		{"G-EVAL", VerifierBoth, "test-quality", false},
		{"G-ACS", VerifierKernel, "correctness", true},
		{"G-PRED", VerifierAudit, "test-quality", false},
		{"G-GOAL", VerifierAudit, "correctness", false},
		{"G-GATE", VerifierAudit, "architecture", false},
		{"G-SCOPE", VerifierBoth, "security", true},
		{"G-DISPO", VerifierKernel, "correctness", false},
		{"G-CONST", VerifierAudit, "correctness", true},
		{"G-EXPL", VerifierAudit, "docs-consistency", false},
		{"G-DOCS", VerifierAudit, "docs-consistency", false},
		{"G-COMMENT", VerifierBoth, "maintainability", true},
		{"G-SIZE", VerifierKernel, "maintainability", true},
	}
	for _, c := range cases {
		v, ok := CriterionVerifier(c.id)
		if !ok || v != c.verifier {
			t.Errorf("CriterionVerifier(%q) = %q,%v, want %q", c.id, v, ok, c.verifier)
		}
		d, ok := CriterionDimension(c.id)
		if !ok || d != c.dimension {
			t.Errorf("CriterionDimension(%q) = %q,%v, want %q", c.id, d, ok, c.dimension)
		}
		if got := CriterionNeverNA(c.id); got != c.never {
			t.Errorf("CriterionNeverNA(%q) = %v, want %v", c.id, got, c.never)
		}
		if !Known(c.dimension) {
			t.Errorf("criterion %q names dimension %q that the index does not define", c.id, c.dimension)
		}
	}
}

func TestCriterionLookups_ResolveConcreteAcceptIDs(t *testing.T) {
	t.Parallel()
	for id, wantNever := range map[string]bool{"G-ACCEPT.audit-x.3": true, "G-ACCEPT.a.b.12": true, "G-ACCEPT.audit-x.eval": false} {
		if d, ok := CriterionDimension(id); !ok || d != "correctness" {
			t.Errorf("CriterionDimension(%q) = %q,%v, want correctness", id, d, ok)
		}
		if v, ok := CriterionVerifier(id); !ok || v != VerifierAudit {
			t.Errorf("CriterionVerifier(%q) = %q,%v, want audit", id, v, ok)
		}
		if got := CriterionNeverNA(id); got != wantNever {
			t.Errorf("CriterionNeverNA(%q) = %v, want %v", id, got, wantNever)
		}
	}
}

func TestCriterionLookups_RefuseUnknownIDs(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"", "G-NOPE", "g-eval", "G-ACCEPT", "G-ACCEPT.task", "G-ACCEPT..1", "G-ACCEPT.t.x", "G-EVAL.1", "G-ACCEPT.task.", "xG-ACCEPT.t.1", "G-ACCEPT.t.1x"} {
		if v, ok := CriterionVerifier(id); ok || v != "" {
			t.Errorf("CriterionVerifier(%q) = %q,%v, want refusal", id, v, ok)
		}
		if d, ok := CriterionDimension(id); ok || d != "" {
			t.Errorf("CriterionDimension(%q) = %q,%v, want refusal", id, d, ok)
		}
		if CriterionNeverNA(id) {
			t.Errorf("CriterionNeverNA(%q) = true for an unknown criterion", id)
		}
	}
}

func TestCertificateKinds_AreTheSixKindsAndACopy(t *testing.T) {
	t.Parallel()
	want := []string{"test", "command", "mutant", "path", "diff", "kernel"}
	got := CertificateKinds()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CertificateKinds() = %v, want %v", got, want)
	}
	got[0] = "tampered"
	if CertificateKinds()[0] != "test" {
		t.Fatal("a caller changed the certificate vocabulary through the returned slice")
	}
}

func TestStandardVersion_IsTheTwelveHexOfSkillThenCompact(t *testing.T) {
	t.Parallel()
	sum := sha256.Sum256([]byte("skill-bytescompact-bytes"))
	want := "quality-index@" + hex.EncodeToString(sum[:])[:12]
	if got := StandardVersion([]byte("skill-bytes"), []byte("compact-bytes")); got != want {
		t.Fatalf("StandardVersion = %q, want %q", got, want)
	}
	const fixed = "quality-index@"
	got := StandardVersion([]byte("a"), []byte("b"))
	if !strings.HasPrefix(got, fixed) || len(got) != len(fixed)+12 {
		t.Fatalf("StandardVersion shape = %q", got)
	}
	if got != "quality-index@fb8e20fc2e4c" {
		t.Fatalf("StandardVersion(a,b) = %q, want the pinned sha256(ab) prefix", got)
	}
}

func TestStandardVersion_ChangesWithEitherFileAndTheirOrder(t *testing.T) {
	t.Parallel()
	base := StandardVersion([]byte("a"), []byte("b"))
	for name, got := range map[string]string{
		"skill changed":   StandardVersion([]byte("a2"), []byte("b")),
		"compact changed": StandardVersion([]byte("a"), []byte("b2")),
		"swapped":         StandardVersion([]byte("b"), []byte("a")),
	} {
		if got == base {
			t.Errorf("%s: StandardVersion did not change", name)
		}
	}
}

func scoresWith(t *testing.T, override map[string]string) Scores {
	t.Helper()
	scores, problems := ParseScores(fullScores(override))
	if len(problems) != 0 {
		t.Fatalf("fixture scores are malformed: %v", problems)
	}
	return scores
}

func TestCapFailedCriteria_ScoreFourOnAFailedDimensionIsRejected(t *testing.T) {
	t.Parallel()
	scores := scoresWith(t, nil)
	problems := CapFailedCriteria(scores, []string{"G-COMMENT"})
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want exactly one", problems)
	}
	for _, frag := range []string{"maintainability", "G-COMMENT", "4", "3"} {
		if !strings.Contains(problems[0], frag) {
			t.Errorf("problem %q does not name %q", problems[0], frag)
		}
	}
}

func TestCappedScore_IsThreeAndTheProblemNamesIt(t *testing.T) {
	t.Parallel()
	if CappedScore != 3 {
		t.Fatalf("CappedScore = %d, want 3", CappedScore)
	}
	p := CapFailedCriteria(scoresWith(t, nil), []string{"G-COMMENT"})
	if len(p) != 1 || !strings.Contains(p[0], fmt.Sprintf("caps its dimension at %d", CappedScore)) {
		t.Fatalf("problems = %v, want the cap value %d named", p, CappedScore)
	}
}

func TestCapFailedCriteria_ScoreFiveIsRejectedAndThreeIsAccepted(t *testing.T) {
	t.Parallel()
	five := scoresWith(t, map[string]string{"maintainability": "- maintainability: 5 — spotless"})
	if p := CapFailedCriteria(five, []string{"G-SIZE"}); len(p) != 1 {
		t.Errorf("a 5 on a FAILed dimension: problems = %v, want one", p)
	}
	three := scoresWith(t, map[string]string{"maintainability": "- maintainability: 3 — CR1: an added comment"})
	if p := CapFailedCriteria(three, []string{"G-COMMENT"}); len(p) != 0 {
		t.Errorf("a 3 on a FAILed dimension: problems = %v, want none", p)
	}
}

func TestCapFailedCriteria_OnlyTheFailedCriterionsDimensionIsCapped(t *testing.T) {
	t.Parallel()
	scores := scoresWith(t, nil)
	if p := CapFailedCriteria(scores, nil); len(p) != 0 {
		t.Errorf("no failed criterion: problems = %v", p)
	}
	p := CapFailedCriteria(scores, []string{"G-SCOPE"})
	if len(p) != 1 || !strings.Contains(p[0], "security") {
		t.Errorf("G-SCOPE caps security only: problems = %v", p)
	}
}

func TestCapFailedCriteria_ResolvesConcreteAcceptIDs(t *testing.T) {
	t.Parallel()
	p := CapFailedCriteria(scoresWith(t, nil), []string{"G-ACCEPT.audit-x.2"})
	if len(p) != 1 || !strings.Contains(p[0], "correctness") || !strings.Contains(p[0], "G-ACCEPT.audit-x.2") {
		t.Errorf("a failed acceptance item caps correctness: problems = %v", p)
	}
}

func TestCapFailedCriteria_TwoFailuresOnOneDimensionAreOneProblemEach(t *testing.T) {
	t.Parallel()
	p := CapFailedCriteria(scoresWith(t, nil), []string{"G-COMMENT", "G-SIZE"})
	if len(p) != 2 {
		t.Errorf("problems = %v, want one per failed criterion", p)
	}
}

func TestCapFailedCriteria_UnknownCriterionIsAProblem(t *testing.T) {
	t.Parallel()
	p := CapFailedCriteria(scoresWith(t, nil), []string{"G-NOPE"})
	if len(p) != 1 || !strings.Contains(p[0], "G-NOPE") || !strings.Contains(p[0], "not a gate criterion") {
		t.Errorf("problems = %v, want the unknown id named", p)
	}
}

func TestCapFailedCriteria_NAAndMissingDimensionsAreSkipped(t *testing.T) {
	t.Parallel()
	scores := scoresWith(t, map[string]string{"security": "- security: N/A — no trust boundary in the diff"})
	if p := CapFailedCriteria(scores, []string{"G-SCOPE"}); len(p) != 0 {
		t.Errorf("an N/A dimension: problems = %v, want none", p)
	}
	if p := CapFailedCriteria(Scores{}, []string{"G-SCOPE"}); len(p) != 0 {
		t.Errorf("a missing dimension: problems = %v, want none", p)
	}
}
