package gc

import (
	"path/filepath"
	"strings"
	"testing"
)

const protectConfigPlain = `{"channels":["loop"]}`

func writeSubscription(t *testing.T, evolveDir, name, config, cursor, pel string) {
	t.Helper()
	subs := filepath.Join(evolveDir, "events", "subs")
	writeFile(t, filepath.Join(subs, name+".json"), config)
	if cursor != "" {
		writeFile(t, filepath.Join(subs, name+".cursor"), cursor)
	}
	if pel != "" {
		writeFile(t, filepath.Join(subs, name+".pel.json"), pel)
	}
}

func expiredSegments(t *testing.T, evolveDir, channelName string, bases ...int64) {
	t.Helper()
	for i, base := range bases {
		writeAged(t, segmentPath(evolveDir, channelName, base), 2<<20, daysAgo(90-i))
	}
}

func assertSegmentsKept(t *testing.T, items map[string]Item, evolveDir, channelName string, bases ...int64) {
	t.Helper()
	for _, base := range bases {
		if it, planned := items[segmentPath(evolveDir, channelName, base)]; planned {
			t.Errorf("segment %d of %s is planned for %+v, want it kept", base, channelName, it)
		}
	}
}

func assertSegmentsDeleted(t *testing.T, items map[string]Item, evolveDir, channelName string, bases ...int64) {
	t.Helper()
	for _, base := range bases {
		if it := items[segmentPath(evolveDir, channelName, base)]; it.Action != ActionDelete {
			t.Errorf("segment %d of %s = %+v, want a delete", base, channelName, it)
		}
	}
}

func TestPlan_ProtectKeepsTheCursorSegmentAndEveryLaterOne(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 0, 100, 200, 300)
	writeSubscription(t, dir, "watcher", protectConfigPlain, `{"loop":150}`, "")

	items := planItems(t, planChannels(t, channelOptions(dir, retention("loop", 1, 1))))

	assertSegmentsKept(t, items, dir, "loop", 100, 200, 300)
	assertSegmentsDeleted(t, items, dir, "loop", 0)
}

func TestPlan_ProtectUsesTheOldestPELCursorOfAGroup(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 0, 100, 200, 300)
	pel := `{"entries":[{"channel":"loop","cursor":180},{"channel":"loop","cursor":120},{"channel":"loop","cursor":260}]}`
	writeSubscription(t, dir, "workers", `{"channels":["loop"],"group":true}`, `{"loop":250}`, pel)

	items := planItems(t, planChannels(t, channelOptions(dir, retention("loop", 1, 1))))

	assertSegmentsKept(t, items, dir, "loop", 100, 200, 300)
	assertSegmentsDeleted(t, items, dir, "loop", 0)
}

func TestPlan_ProtectTakesTheLowerOfTheGroupCursorAndTheOldestPELCursor(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 0, 100, 200, 300)
	pel := `{"entries":[{"channel":"loop","cursor":280}]}`
	writeSubscription(t, dir, "workers", `{"channels":["loop"],"group":true}`, `{"loop":150}`, pel)

	items := planItems(t, planChannels(t, channelOptions(dir, retention("loop", 1, 1))))

	assertSegmentsKept(t, items, dir, "loop", 100, 200, 300)
	assertSegmentsDeleted(t, items, dir, "loop", 0)
}

func TestPlan_ProtectTakesTheLowestCursorAcrossSubscriptions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 0, 100, 200, 300)
	writeSubscription(t, dir, "ahead", protectConfigPlain, `{"loop":250}`, "")
	writeSubscription(t, dir, "behind", protectConfigPlain, `{"loop":120}`, "")

	items := planItems(t, planChannels(t, channelOptions(dir, retention("loop", 1, 1))))

	assertSegmentsKept(t, items, dir, "loop", 100, 200, 300)
	assertSegmentsDeleted(t, items, dir, "loop", 0)
}

func TestPlan_ProtectHoldsNothingForAPausedSubscription(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 0, 100, 200, 300)
	writeSubscription(t, dir, "idle", `{"channels":["loop"],"paused":true}`, `{"loop":0}`, "")
	writeSubscription(t, dir, "live", protectConfigPlain, `{"loop":250}`, "")

	items := planItems(t, planChannels(t, channelOptions(dir, retention("loop", 1, 1))))

	assertSegmentsKept(t, items, dir, "loop", 200, 300)
	assertSegmentsDeleted(t, items, dir, "loop", 0, 100)
}

func TestPlan_ProtectHoldsOnlyTheChannelThatTheCursorNames(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 0, 100, 200)
	expiredSegments(t, dir, "ship", 0, 100, 200)
	writeSubscription(t, dir, "shipwatch", `{"channels":["ship"]}`, `{"ship":150}`, "")

	items := planItems(t, planChannels(t, channelOptions(dir, retention("loop", 1, 1), retention("ship", 1, 1))))

	assertSegmentsKept(t, items, dir, "ship", 100, 200)
	assertSegmentsDeleted(t, items, dir, "ship", 0)
	assertSegmentsDeleted(t, items, dir, "loop", 0, 100)
	assertSegmentsKept(t, items, dir, "loop", 200)
}

func TestPlan_ProtectKeepsEverySegmentWhenTheCursorIsBelowTheOldestOne(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 100, 200, 300)
	writeSubscription(t, dir, "watcher", protectConfigPlain, `{"loop":0}`, "")

	items := planItems(t, planChannels(t, channelOptions(dir, retention("loop", 1, 1))))

	assertSegmentsKept(t, items, dir, "loop", 100, 200, 300)
}

func TestPlan_ProtectKeepsTheWholeChannelAndWarnsWhenACursorFileIsCorrupt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 0, 100, 200, 300)
	writeSubscription(t, dir, "watcher", protectConfigPlain, `{"loop":`, "")

	m := planChannels(t, channelOptions(dir, retention("loop", 1, 1)))

	assertSegmentsKept(t, planItems(t, m), dir, "loop", 0, 100, 200, 300)
	if !strings.Contains(strings.Join(m.Warnings, "\n"), "watcher.cursor") {
		t.Errorf("Warnings = %q, want a line that names watcher.cursor", m.Warnings)
	}
}

func TestPlan_ProtectKeepsTheWholeChannelAndWarnsWhenAPELFileIsCorrupt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 0, 100, 200, 300)
	writeSubscription(t, dir, "workers", `{"channels":["loop"],"group":true}`, `{"loop":250}`, `{"entries":`)

	m := planChannels(t, channelOptions(dir, retention("loop", 1, 1)))

	assertSegmentsKept(t, planItems(t, m), dir, "loop", 0, 100, 200, 300)
	if !strings.Contains(strings.Join(m.Warnings, "\n"), "workers.pel.json") {
		t.Errorf("Warnings = %q, want a line that names workers.pel.json", m.Warnings)
	}
}

func TestPlan_ProtectWithNoSubscriptionDirectoryAddsNoWarning(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	expiredSegments(t, dir, "loop", 0, 100)

	m := planChannels(t, channelOptions(dir, retention("loop", 1, 128)))

	assertSegmentsDeleted(t, planItems(t, m), dir, "loop", 0)
	if len(m.Warnings) != 0 {
		t.Errorf("Warnings = %q, want none without a subscription directory", m.Warnings)
	}
}
