//go:build acs

package cycle2739

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	feedAgent       = "scout"
	feedProbeWait   = 200 * time.Millisecond
	feedMaxProbes   = 50
	feedSettle      = 500 * time.Millisecond
	feedSeedText    = "seed-line"
	feedPrintedKind = "assistant_text"
)

func feedPath(workspace string) string {
	return filepath.Join(workspace, feedAgent+"-channel.ndjson")
}

func appendFeedLine(t *testing.T, path string, seq int, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	line := `{"seq":` + strconv.Itoa(seq) + `,"kind":"` + feedPrintedKind + `","data":{"text":"` + text + `"}}` + "\n"
	if _, err := f.WriteString(line); err != nil {
		t.Fatal(err)
	}
}

func startFeedFollow(t *testing.T, workspace string) *liveWatch {
	t.Helper()
	return startStream(t, "bridge", "watch", "--workspace="+workspace, "--agent="+feedAgent, "--follow")
}

func (w *liveWatch) printedText(text string) int {
	n := 0
	for _, line := range w.seen {
		if strings.Contains(line, text) {
			n++
		}
	}
	return n
}

func (w *liveWatch) waitFor(text string) {
	w.t.Helper()
	for range feedMaxProbes {
		if w.printedText(text) > 0 {
			return
		}
		w.next(feedProbeWait)
	}
	w.t.Fatalf("the follow never printed %q within %d probes; printed %q", text, feedMaxProbes, w.seen)
}

func (w *liveWatch) appendUntilPrinted(path string, firstSeq int, text string) {
	w.t.Helper()
	time.Sleep(feedSettle)
	for n := 0; n < feedMaxProbes; n++ {
		appendFeedLine(w.t, path, firstSeq+n, text+"-"+strconv.Itoa(n))
		w.next(feedProbeWait)
		if w.printedText(text+"-") > 0 {
			return
		}
	}
	w.t.Fatalf("a line appended to the existing feed was never printed in %d probes: the follow did not wake on the append; printed %q", feedMaxProbes, w.seen)
}

func TestC2739_013_BridgeWatchFollowPrintsALineAppendedToAnExistingFeedThroughTheKernelWake(t *testing.T) {
	workspace := t.TempDir()
	path := feedPath(workspace)
	appendFeedLine(t, path, 1, feedSeedText)
	w := startFeedFollow(t, workspace)
	w.waitFor(feedSeedText)

	w.appendUntilPrinted(path, 2, "armed")
	w.appendUntilPrinted(path, 100, "woken")
}

func TestC2739_014_BridgeWatchFollowPrintsEveryLineOfABurstAppendedAfterTheArmOnceAndInOrder(t *testing.T) {
	workspace := t.TempDir()
	path := feedPath(workspace)
	appendFeedLine(t, path, 1, feedSeedText)
	w := startFeedFollow(t, workspace)
	w.waitFor(feedSeedText)
	w.appendUntilPrinted(path, 2, "armed")

	for i, text := range []string{"burst-a", "burst-b", "burst-c"} {
		appendFeedLine(t, path, 100+i, text)
	}
	w.waitFor("burst-c")
	for len(w.lines) > 0 && w.next(feedProbeWait) {
	}

	prev := -1
	for _, text := range []string{"burst-a", "burst-b", "burst-c"} {
		if n := w.printedText(text); n != 1 {
			t.Errorf("%q printed %d times, want exactly once; printed %q", text, n, w.seen)
		}
		at := indexOfLine(w.seen, text)
		if at < prev {
			t.Errorf("%q printed before an earlier line of the burst: %q", text, w.seen)
		}
		prev = at
	}
}

func TestC2739_015_BridgeWatchFollowOfAFeedThatAppearsLaterPrintsTheCreatingLineAndTheLinesAppendedAfterIt(t *testing.T) {
	workspace := t.TempDir()
	path := feedPath(workspace)
	w := startFeedFollow(t, workspace)

	w.appendUntilPrinted(path, 1, "creating")
	w.appendUntilPrinted(path, 100, "after-creation")
}

func indexOfLine(lines []string, text string) int {
	for i, line := range lines {
		if strings.Contains(line, text) {
			return i
		}
	}
	return -1
}
