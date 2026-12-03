package incidentkb_test

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

const sampleID = "2026-11-19-sample"

func problemsOf(t *testing.T, doc string) []string {
	t.Helper()
	rendered, err := incidentkb.RenderFor(sampleID, []byte(doc))
	if err != nil {
		t.Fatalf("the record does not render: %v", err)
	}
	return incidentkb.CheckBytes(sampleID, rendered)
}

func withoutLandedChange(doc string) string {
	doc = strings.Replace(doc, "prs: [101]", "prs: []", 1)
	return strings.Replace(doc, "pr: 101,", "pr: 0,", 1)
}

func withStatus(doc, status string) string {
	return strings.Replace(doc, "status: fixed", "status: "+status, 1)
}

func withResults(doc string, results string) string {
	return strings.Replace(doc, "results: []", "results: "+results, 1)
}

const threePassingResults = `[{check: 1, observed: 0, verdict: pass, at: "2026-11-20T00:00:00Z"}, {check: 2, observed: 0, verdict: pass, at: "2026-11-21T00:00:00Z"}, {check: 3, observed: 0, verdict: pass, at: "2026-11-22T00:00:00Z"}]`

func TestCheck_AFixedRecordNeedsALandedChange(t *testing.T) {
	t.Parallel()
	if problems := problemsOf(t, sampleRecordDoc()); len(problems) != 0 {
		t.Fatalf("control: a fixed record with a PR must pass: %v", problems)
	}
	if problems := problemsOf(t, withoutLandedChange(sampleRecordDoc())); len(problems) == 0 {
		t.Fatal("a fixed record with no PR and no commit must be refused")
	}
}

func TestCheck_AnOpenRecordNeedsNoLandedChange(t *testing.T) {
	t.Parallel()
	doc := withStatus(withoutLandedChange(sampleRecordDoc()), "open")
	if problems := problemsOf(t, doc); len(problems) != 0 {
		t.Fatalf("an open record has no change to land yet: %v", problems)
	}
}

func TestCheck_AVerifiedRecordNeedsItsChecks(t *testing.T) {
	t.Parallel()
	verifiedFewResults := withStatus(sampleRecordDoc(), "verified")
	if problems := problemsOf(t, verifiedFewResults); len(problems) == 0 {
		t.Fatal("a verified record with 0 results for 3 checks must be refused")
	}
	oneOfThree := withResults(verifiedFewResults, `[{check: 1, observed: 0, verdict: pass, at: "2026-11-20T00:00:00Z"}]`)
	if problems := problemsOf(t, oneOfThree); len(problems) == 0 {
		t.Fatal("a verified record with 1 result for 3 checks must be refused")
	}
	allThree := withResults(verifiedFewResults, threePassingResults)
	if problems := problemsOf(t, allThree); len(problems) != 0 {
		t.Fatalf("a verified record with every result must pass: %v", problems)
	}
}

func TestCheck_AFixedRecordNeedsNoResultsYet(t *testing.T) {
	t.Parallel()
	if problems := problemsOf(t, sampleRecordDoc()); len(problems) != 0 {
		t.Fatalf("a fixed record is waiting for its checks: %v", problems)
	}
}
