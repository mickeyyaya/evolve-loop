package signalcenter

import (
	"errors"
	"strings"
	"testing"
)

func shipVerifyParts() SixParts {
	return SixParts{
		Operation: "ship verify: control-plane check",
		Item:      "go/internal/core/resume_execution.go",
		Cause:     "the lane tree differs from the audited base at this path",
		Evidence:  "git diff --name-only <base> -- <path> in the lane worktree",
		Impact:    "blocked: the cycle does not ship",
		NextStep:  "Restore the file in the lane, or route the item to the console",
	}
}

const shipVerifyText = "operation: ship verify: control-plane check | item: go/internal/core/resume_execution.go | " +
	"cause: the lane tree differs from the audited base at this path | " +
	"evidence: git diff --name-only <base> -- <path> in the lane worktree | " +
	"impact: blocked: the cycle does not ship | " +
	"next step: Restore the file in the lane, or route the item to the console"

func TestSixParts_TextIsTheSixLabelledPartsInOrder(t *testing.T) {
	t.Parallel()

	if got := shipVerifyParts().Text(); got != shipVerifyText {
		t.Errorf("Text() =\n%q\nwant\n%q", got, shipVerifyText)
	}
}

func TestCompareSixParts_AMessageWithAllSixPartsAndTheExpectedWordsPasses(t *testing.T) {
	t.Parallel()

	if err := CompareSixParts(shipVerifyText, shipVerifyParts()); err != nil {
		t.Errorf("CompareSixParts rejected a complete message: %v", err)
	}
}

func TestCompareSixParts_AMessageWithAMissingPartFailsAndNamesThePart(t *testing.T) {
	t.Parallel()

	cases := []struct {
		part    string
		segment string
	}{
		{"operation", "operation: ship verify: control-plane check | "},
		{"item", "item: go/internal/core/resume_execution.go | "},
		{"cause", "cause: the lane tree differs from the audited base at this path | "},
		{"evidence", "evidence: git diff --name-only <base> -- <path> in the lane worktree | "},
		{"impact", "impact: blocked: the cycle does not ship | "},
	}
	for _, c := range cases {
		t.Run(c.part, func(t *testing.T) {
			t.Parallel()
			missing := strings.Replace(shipVerifyText, c.segment, "", 1)
			if missing == shipVerifyText {
				t.Fatalf("fixture segment for %s does not occur in the text", c.part)
			}
			var perr *PartError
			if err := CompareSixParts(missing, shipVerifyParts()); !errors.As(err, &perr) || perr.Part != c.part {
				t.Errorf("CompareSixParts without %s = %v, want a *PartError for %q", c.part, err, c.part)
			}
		})
	}

	t.Run("next step", func(t *testing.T) {
		t.Parallel()
		missing := strings.TrimSuffix(shipVerifyText, " | next step: Restore the file in the lane, or route the item to the console")
		var perr *PartError
		if err := CompareSixParts(missing, shipVerifyParts()); !errors.As(err, &perr) || perr.Part != "next step" {
			t.Errorf("CompareSixParts without the next step = %v, want a *PartError for %q", err, "next step")
		}
	})
}

func TestCompareSixParts_ALabelWithAnEmptyValueFailsAsAMissingPart(t *testing.T) {
	t.Parallel()

	emptyCause := strings.Replace(shipVerifyText, "cause: the lane tree differs from the audited base at this path", "cause: ", 1)
	var perr *PartError
	if err := CompareSixParts(emptyCause, shipVerifyParts()); !errors.As(err, &perr) || perr.Part != "cause" {
		t.Errorf("CompareSixParts with an empty cause = %v, want a *PartError for %q", err, "cause")
	}
}

func TestCompareSixParts_AnExpectedPartThatIsEmptyFailsEvenWhenTheTextMatches(t *testing.T) {
	t.Parallel()

	want := shipVerifyParts()
	want.Cause = ""
	var perr *PartError
	if err := CompareSixParts(want.Text(), want); !errors.As(err, &perr) || perr.Part != "cause" {
		t.Errorf("CompareSixParts with an empty expected cause = %v, want a *PartError for %q", err, "cause")
	}
}

func TestCompareSixParts_ABareUnknownCauseFailsAndUnknownWithWhatWasCheckedPasses(t *testing.T) {
	t.Parallel()

	bare := shipVerifyParts()
	bare.Cause = "unknown"
	var perr *PartError
	if err := CompareSixParts(bare.Text(), bare); !errors.As(err, &perr) || perr.Part != "cause" {
		t.Errorf("a bare unknown cause = %v, want a *PartError for %q", err, "cause")
	}

	checked := shipVerifyParts()
	checked.Cause = "unknown; checked the lane tree, the audited base and the path list"
	if err := CompareSixParts(checked.Text(), checked); err != nil {
		t.Errorf("unknown with what was checked must pass: %v", err)
	}
}

func TestCompareSixParts_ACompleteMessageWithADifferentWordFailsTheEquality(t *testing.T) {
	t.Parallel()

	drifted := strings.Replace(shipVerifyText, "blocked: the cycle does not ship", "blocked: the cycle may ship", 1)
	err := CompareSixParts(drifted, shipVerifyParts())
	if err == nil {
		t.Fatal("CompareSixParts accepted a message whose impact differs from the expected text")
	}
	var perr *PartError
	if errors.As(err, &perr) {
		t.Errorf("a differing word is a mismatch, not a missing part: %v", err)
	}
}

func TestCompareSixParts_FragmentsOfTheExpectedTextAreNotEnough(t *testing.T) {
	t.Parallel()

	for _, fragment := range []string{"", "ship verify", shipVerifyParts().Cause, shipVerifyText + " | extra: word"} {
		if err := CompareSixParts(fragment, shipVerifyParts()); err == nil {
			t.Errorf("CompareSixParts accepted %q", fragment)
		}
	}
}
