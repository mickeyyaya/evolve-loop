//go:build acs

package cycle2767

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const recordOutputCap = 4096

const tipOfTheBatch = "7777777777777777777777777777777777777777"

func okLines(pkg string, n int) string {
	return strings.Repeat("ok  \tgithub.com/x/y/"+pkg+"\t0.5s\n", n)
}

func storedTierOutput(t *testing.T, redOutput string) string {
	t.Helper()
	ci := integration.LocalCI{
		Dir: t.TempDir(),
		Pack: []integration.PackStep{{
			Name: "cover-changed",
			Run: func(context.Context, string, string) (integration.TestOutcome, error) {
				return integration.TestOutcome{Green: false, Output: redOutput}, nil
			},
		}},
	}
	verdict, err := ci.Watch(context.Background(), integration.PR{Tip: tipOfTheBatch})
	if err != nil || verdict != integration.Red {
		t.Fatalf("Watch = %q, %v; want a red verdict", verdict, err)
	}
	rec, coverage, err := ci.Read(tipOfTheBatch)
	if err != nil || coverage != integration.Covers || len(rec.Tiers) != 1 {
		t.Fatalf("Read = %+v, %v, %v; want the one-tier record that covers the pack", rec, coverage, err)
	}
	return rec.Tiers[0].Output
}

func TestC2767_001_ARedTierRecordKeepsTheMessageOfAFailedTestFromTheMiddleOfALongOutput(t *testing.T) {
	middle := "--- FAIL: TestMiddle (0.00s)\n    mid_test.go:9: want 3 got 4\n        detail line of the same message\nFAIL\nFAIL\tgithub.com/x/y/mid\t0.1s\n"
	long := okLines("before", 300) + middle + okLines("after", 300) + "make: *** [test-integration] Error 1\n"
	if tail := len(long) - strings.Index(long, middle); tail < 2*recordOutputCap {
		t.Fatalf("fixture: %d bytes after the failure are too few to push it outside the tail", tail)
	}

	got := storedTierOutput(t, long)

	for _, want := range []string{"--- FAIL: TestMiddle", "mid_test.go:9: want 3 got 4", "detail line of the same message"} {
		if !strings.Contains(got, want) {
			t.Errorf("the stored output lost %q:\n%s", want, got)
		}
	}
}

func TestC2767_002_ARedTierRecordKeepsTheMessageOfEachFailedTestAndOfEachFailedSubtest(t *testing.T) {
	alpha := "--- FAIL: TestAlpha (0.00s)\n    alpha_test.go:11: alpha wanted 1 got 2\nFAIL\nFAIL\tgithub.com/x/y/alpha\t0.2s\n"
	beta := "--- FAIL: TestBeta (0.00s)\n    --- FAIL: TestBeta/sub (0.00s)\n        beta_test.go:21: beta sub wanted x got y\nFAIL\nFAIL\tgithub.com/x/y/beta\t0.3s\n"
	long := okLines("one", 200) + alpha + okLines("two", 200) + beta + okLines("three", 200)

	got := storedTierOutput(t, long)

	for _, want := range []string{"alpha_test.go:11: alpha wanted 1 got 2", "beta_test.go:21: beta sub wanted x got y", "--- FAIL: TestBeta/sub"} {
		if !strings.Contains(got, want) {
			t.Errorf("the stored output lost %q:\n%s", want, got)
		}
	}
}

func TestC2767_003_ARedTierRecordSpendsNoBudgetOnAnIndentedLineThatNoFailureOwns(t *testing.T) {
	unowned := "    unowned_test.go:5: a log line of a test that passed\n"
	failing := "--- FAIL: TestOwner (0.00s)\n    owner_test.go:3: the owned message\nFAIL\n"
	long := okLines("a", 150) + unowned + okLines("b", 150) + failing + okLines("c", 150)

	got := storedTierOutput(t, long)

	if !strings.Contains(got, "owner_test.go:3: the owned message") {
		t.Errorf("the stored output lost the owned message:\n%s", got)
	}
	if strings.Contains(got, "unowned_test.go:5") {
		t.Errorf("the stored output kept an indented line that follows no failure line:\n%s", got)
	}
}

func TestC2767_004_TheCapStillBoundsARecordWhenManyTestsFailWithLongMessages(t *testing.T) {
	var flood strings.Builder
	for i := range 300 {
		fmt.Fprintf(&flood, "--- FAIL: TestFlood%03d (0.00s)\n    flood_test.go:%d: message of flood test %03d %s\n", i, i+1, i, strings.Repeat("m", 60))
	}
	flood.WriteString("FAIL\nmake: *** [test-integration] Error 1\n")
	giant := "--- FAIL: TestGiant (0.00s)\n    giant_test.go:1: " + strings.Repeat("g", 3*recordOutputCap) + "\n"

	for name, out := range map[string]string{"many failures": flood.String(), "one giant message": okLines("x", 100) + giant + okLines("y", 100)} {
		got := storedTierOutput(t, out)

		if len(got) > recordOutputCap {
			t.Errorf("%s: the stored output has %d bytes, over the cap of %d", name, len(got), recordOutputCap)
		}
		if !strings.Contains(got, "TestFlood000") && !strings.Contains(got, "TestGiant") {
			t.Errorf("%s: the stored output keeps no failure line:\n%s", name, got[:min(200, len(got))])
		}
	}
	got := storedTierOutput(t, flood.String())
	if !strings.Contains(got, "flood_test.go:1: message of flood test 000") {
		t.Errorf("the first failed test lost its message when the failures fill the cap:\n%s", got[:min(300, len(got))])
	}
}

func TestC2767_005_TheBatchCommandPrintsTheMessageOfEachRedTestOfARedLocalTier(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: "./cmd/evolve",
		Pattern: "^TestIntegrationBatchLocalPrintsTheMessageOfEachRedTest$",
		Names:   []string{"TestIntegrationBatchLocalPrintsTheMessageOfEachRedTest"},
	})
}
