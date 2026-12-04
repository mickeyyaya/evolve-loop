package integration

import (
	"context"
	"strings"
	"testing"
)

func storedOutput(t *testing.T, out string) string {
	t.Helper()
	ci := newScriptedCI(t, &scriptedTier{name: "cover-changed", reply: func(int) (TestOutcome, error) { return TestOutcome{Output: out}, nil }})
	if _, err := ci.Watch(context.Background(), PR{Tip: sha('7')}); err != nil {
		t.Fatal(err)
	}
	rec, coverage, err := ci.Read(sha('7'))
	if err != nil || coverage != Covers {
		t.Fatalf("Read = %v, %v; want the record that covers the pack", coverage, err)
	}
	return rec.Tiers[0].Output
}

func TestLocalCIRunKeepsTheFailureLineThatFallsOutsideTheTail(t *testing.T) {
	t.Parallel()
	incident := "--- FAIL: TestFlaky (0.10s)\nFAIL\tgithub.com/x/y/pkg\t1.234s\n" + strings.Repeat("ok  \tgithub.com/x/y/other\t0.5s\n", 400) + "FAIL\nmake: *** [test-integration] Error 1\n"

	got := storedOutput(t, incident)

	for _, want := range []string{"--- FAIL: TestFlaky", "FAIL\tgithub.com/x/y/pkg\t1.234s", "make: *** [test-integration] Error 1"} {
		if !strings.Contains(got, want) {
			t.Errorf("the stored output lost %q:\n%s", want, got)
		}
	}
	if len(got) > tierOutputLimit {
		t.Errorf("the stored output has %d bytes, over the limit of %d", len(got), tierOutputLimit)
	}
	if !strings.HasSuffix(got, "make: *** [test-integration] Error 1\n") {
		t.Errorf("the stored output must still end with the tail of the run: %q", got[max(0, len(got)-80):])
	}
}

func TestLocalCIRunKeepsWholeAFailureLineThatStraddlesTheTailStart(t *testing.T) {
	t.Parallel()
	failLine := "FAIL\tgithub.com/x/y/straddle\t1.0s\n"
	lastLine := strings.Repeat("z", 4091) + "\n"
	out := strings.Repeat("ok  \tgithub.com/x/y/other\t0.5s\n", 50) + failLine + lastLine
	if cut := len(out) - tierOutputLimit; cut <= strings.Index(out, failLine) || cut >= strings.Index(out, failLine)+len(failLine) {
		t.Fatalf("fixture: the tail start %d must fall inside the failure line", cut)
	}

	got := storedOutput(t, out)

	if want := failLine + out[len(out)-(tierOutputLimit-len(failLine)):]; got != want {
		t.Errorf("stored %d bytes starting %q; want the whole failure line first, then the last %d bytes of the run", len(got), got[:min(40, len(got))], tierOutputLimit-len(failLine))
	}
}

func TestLocalCIRunKeepsEachKindOfFailureMarker(t *testing.T) {
	t.Parallel()
	filler := strings.Repeat("ok  \tpkg\t0.5s\n", 500)
	for _, marker := range []string{
		"--- FAIL: TestA (0.00s)",
		"    --- FAIL: TestA/sub (0.00s)",
		"FAIL\tpkg/a\t0.1s",
		"panic: runtime error: index out of range",
		"make: *** [test-integration] Error 1",
		"panic: test timed out after 10m0s",
		"signal: killed, timed out waiting",
	} {
		got := storedOutput(t, marker+"\n"+filler+"last line\n")

		if !strings.Contains(got, marker+"\n") || !strings.HasSuffix(got, "last line\n") || len(got) > tierOutputLimit {
			t.Errorf("marker %q: stored %d bytes, ends %q; want the marker, the tail and at most %d bytes", marker, len(got), got[max(0, len(got)-20):], tierOutputLimit)
		}
	}
}

func TestLocalCIRunKeepsTheFailureLinesFirstWhenTheyFillTheLimit(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	for b.Len() < 3*tierOutputLimit {
		b.WriteString("--- FAIL: TestMany (0.00s)\n")
	}
	b.WriteString("the final line\n")

	got := storedOutput(t, b.String())

	if len(got) > tierOutputLimit || !strings.HasPrefix(got, "--- FAIL: TestMany") {
		t.Errorf("stored %d bytes starting %q; want at most %d bytes of failure lines", len(got), got[:min(30, len(got))], tierOutputLimit)
	}
}

func TestLocalCIRunKeepsAShortOutputWhole(t *testing.T) {
	t.Parallel()
	short := "FAIL\tpkg\t1s\nmake: *** [x] Error 1\n"

	if got := storedOutput(t, short); got != short {
		t.Errorf("stored %q, want %q", got, short)
	}
}

func TestLocalCIRunDoesNotRepeatAFailureLineThatTheTailKeeps(t *testing.T) {
	t.Parallel()
	got := storedOutput(t, strings.Repeat("noise line of text here\n", 400)+"FAIL\tpkg\t1s\n")

	if n := strings.Count(got, "FAIL\tpkg"); n != 1 {
		t.Errorf("the failure line appears %d times, want 1:\n%s", n, got[max(0, len(got)-120):])
	}
}

func TestLocalCIRunKeepsFailureBlockMessagesWithoutPassingLogs(t *testing.T) {
	t.Parallel()
	out := strings.Join([]string{
		"    unowned_test.go:1: log of passing test",
		strings.Repeat("ok  \tpkg/before\t0.1s\n", 200),
		"--- FAIL: TestParent (0.01s)",
		"    parent_test.go:4: timed out waiting for step",
		"    --- PASS: TestParent/ok (0.00s)",
		"        ok_test.go:7: log inside passing subtest",
		"    --- FAIL: TestParent/bad (0.01s)",
		"        bad_test.go:9: want 1 got 2",
		"FAIL",
		strings.Repeat("ok  \tpkg/after\t0.1s\n", 200),
	}, "\n")

	got := storedOutput(t, out)

	for _, want := range []string{"parent_test.go:4: timed out waiting for step", "bad_test.go:9: want 1 got 2"} {
		if !strings.Contains(got, want) {
			t.Errorf("stored output lost %q:\n%s", want, got)
		}
	}
	for _, drop := range []string{"unowned_test.go:1", "ok_test.go:7"} {
		if strings.Contains(got, drop) {
			t.Errorf("stored output kept %q:\n%s", drop, got)
		}
	}
}

func TestFailureLinesExtractsOnlyFailureBlocks(t *testing.T) {
	t.Parallel()
	in := "ok  \tpkg/quiet\t0.1s\n--- FAIL: TestA (0.00s)\n    a_test.go:3: boom\nFAIL\tpkg/a\t0.1s"

	got := FailureLines(in)

	want := "--- FAIL: TestA (0.00s)\n    a_test.go:3: boom\nFAIL\tpkg/a\t0.1s\n"
	if got != want {
		t.Errorf("FailureLines = %q, want %q", got, want)
	}
}
