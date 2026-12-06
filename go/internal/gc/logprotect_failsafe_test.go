package gc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlan_ProtectKeepsEveryChannelAndWarnsWhenASubscriptionConfigIsCorrupt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 0, 100, 200)
	writeSubscription(t, dir, "broken", `{"channels":`, "", "")

	m := planChannels(t, channelOptions(dir, retention("loop", 1, 1)))

	assertSegmentsKept(t, planItems(t, m), dir, "loop", 0, 100, 200)
	if !strings.Contains(strings.Join(m.Warnings, "\n"), "broken.json") {
		t.Errorf("Warnings = %q, want a line that names broken.json", m.Warnings)
	}
}

func TestPlan_ProtectKeepsTheWholeChannelWhenACursorFileCannotBeRead(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 0, 100, 200)
	writeSubscription(t, dir, "watcher", protectConfigPlain, "", "")
	if err := os.Mkdir(filepath.Join(dir, "events", "subs", "watcher.cursor"), 0o755); err != nil {
		t.Fatal(err)
	}

	m := planChannels(t, channelOptions(dir, retention("loop", 1, 1)))

	assertSegmentsKept(t, planItems(t, m), dir, "loop", 0, 100, 200)
}

func TestPlan_ProtectHoldsEverySegmentForASubscriptionWithoutACursorFile(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 0, 100, 200)
	writeSubscription(t, dir, "fresh", protectConfigPlain, "", "")

	items := planItems(t, planChannels(t, channelOptions(dir, retention("loop", 1, 1))))

	assertSegmentsKept(t, items, dir, "loop", 0, 100, 200)
}
