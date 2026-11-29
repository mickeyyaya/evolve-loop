package gc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGoCacheSource_ZeroDirScansAndAppliesNothing(t *testing.T) {
	var chk Check = gocacheCheck{}
	items, err := chk.Scan(context.Background(), CheckContext{GoCache: GoCacheSource{}})
	if err != nil || len(items) != 0 {
		t.Fatalf("Scan = %v, %v, want no items", items, err)
	}
	if err := chk.Apply(context.Background(), CheckContext{}); err != nil {
		t.Fatalf("Apply = %v", err)
	}
}

func TestGoCacheCheck_ScanListsAnAgedEntryWithItsRule(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	p := filepath.Join(dir, "ab", "ab01-a")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("xx"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := now.Add(-30 * time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	cc := CheckContext{Policy: Policy{GoCacheTTLHours: 24}, GoCache: GoCacheSource{Dir: dir, Now: func() time.Time { return now }}}
	items, err := gocacheCheck{}.Scan(context.Background(), cc)
	if err != nil {
		t.Fatal(err)
	}
	want := CheckItem{Subject: p, Action: "remove", Rule: "gocache.age", Evidence: "size=2 age=30h0m0s"}
	if len(items) != 1 || items[0] != want {
		t.Fatalf("items = %+v, want [%+v]", items, want)
	}
}

var checkGoCacheNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func checkGoCacheEntry(t *testing.T, dir, rel string, size int64, age time.Duration) string {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	stamp := checkGoCacheNow.Add(-age)
	if err := os.Chtimes(p, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	return p
}

func checkGoCacheContext(dir string, pol Policy, held func(string) (bool, error)) CheckContext {
	return CheckContext{Policy: pol, GoCache: GoCacheSource{Dir: dir, Now: func() time.Time { return checkGoCacheNow }, Held: held}}
}

func lockedGoCacheShard(t *testing.T, dir string) {
	t.Helper()
	shard := filepath.Join(dir, "ab")
	if err := os.MkdirAll(shard, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(shard, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(shard, 0o755) })
}

func TestGoCacheCheck_ScanAndApplyRefuseAMissingCacheDir(t *testing.T) {
	cc := checkGoCacheContext(filepath.Join(t.TempDir(), "gone"), Policy{GoCacheTTLHours: 24}, nil)
	if items, err := (gocacheCheck{}).Scan(context.Background(), cc); err == nil || items != nil {
		t.Fatalf("Scan = %v, %v, want an error", items, err)
	}
	if err := (gocacheCheck{}).Apply(context.Background(), cc); err == nil {
		t.Fatal("Apply of a missing cache dir returned nil")
	}
}

func TestGoCacheCheck_ScanAndApplyReportAnUnreadableShard(t *testing.T) {
	dir := t.TempDir()
	lockedGoCacheShard(t, dir)
	cc := checkGoCacheContext(dir, Policy{GoCacheTTLHours: 24}, nil)
	if items, err := (gocacheCheck{}).Scan(context.Background(), cc); err == nil || items != nil {
		t.Fatalf("Scan = %v, %v, want the list error", items, err)
	}
	if err := (gocacheCheck{}).Apply(context.Background(), cc); err == nil {
		t.Fatal("Apply returned nil although the shard could not be read")
	}
}

func TestGoCacheCheck_ScanListsHoldStatesWithTheirEvidence(t *testing.T) {
	dir := t.TempDir()
	held := checkGoCacheEntry(t, dir, "ab/ab01-a", 2, 30*time.Hour)
	unknown := checkGoCacheEntry(t, dir, "ab/ab02-a", 3, 31*time.Hour)
	free := checkGoCacheEntry(t, dir, "ab/ab03-a", 4, 32*time.Hour)
	probe := func(p string) (bool, error) {
		switch p {
		case held:
			return true, nil
		case unknown:
			return false, errors.New("lsof failed")
		}
		return false, nil
	}
	items, err := (gocacheCheck{}).Scan(context.Background(), checkGoCacheContext(dir, Policy{GoCacheTTLHours: 24}, probe))
	if err != nil {
		t.Fatal(err)
	}
	actions := map[string]string{}
	evidence := map[string]string{}
	for _, it := range items {
		actions[it.Subject] = it.Action
		evidence[it.Subject] = it.Evidence
	}
	if len(items) != 3 || actions[free] != "remove" || actions[held] == "remove" || actions[unknown] == "remove" || actions[held] == actions[unknown] {
		t.Fatalf("actions = %v, want free removed and the held and unknown entries spared with distinct actions", actions)
	}
	if !strings.Contains(evidence[unknown], "liveness unknown: lsof failed") || strings.Contains(evidence[held], "liveness unknown") {
		t.Fatalf("evidence = %v", evidence)
	}
}

func TestGoCacheCheck_ScanListsTheLeastRecentEntryOverTheCapAndApplyRemovesIt(t *testing.T) {
	dir := t.TempDir()
	old := checkGoCacheEntry(t, dir, "ab/ab01-a", 700_000_000, 10*time.Hour)
	recent := checkGoCacheEntry(t, dir, "ab/ab02-a", 700_000_000, 5*time.Hour)
	cc := checkGoCacheContext(dir, Policy{GoCacheTTLHours: 24, GoCacheMaxGB: 1}, nil)
	items, err := (gocacheCheck{}).Scan(context.Background(), cc)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Subject != old || items[0].Rule != "gocache.cap" || items[0].Action != "remove" {
		t.Fatalf("items = %+v, want the least recent entry under gocache.cap", items)
	}
	if err := (gocacheCheck{}).Apply(context.Background(), cc); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("over-cap entry survived: %v", err)
	}
	if _, err := os.Stat(recent); err != nil {
		t.Errorf("recent entry removed: %v", err)
	}
}

func TestGoCacheCheck_ApplySparesEntriesOfUnknownLivenessWithoutFailing(t *testing.T) {
	dir := t.TempDir()
	aged := checkGoCacheEntry(t, dir, "ab/ab01-a", 2, 30*time.Hour)
	capped := checkGoCacheEntry(t, dir, "ab/ab02-a", 700_000_000, 10*time.Hour)
	checkGoCacheEntry(t, dir, "ab/ab03-a", 700_000_000, 5*time.Hour)
	probe := func(string) (bool, error) { return false, errors.New("lsof failed") }
	cc := checkGoCacheContext(dir, Policy{GoCacheTTLHours: 24, GoCacheMaxGB: 1}, probe)
	if err := (gocacheCheck{}).Apply(context.Background(), cc); err != nil {
		t.Fatalf("Apply = %v, want spared entries to be no failure", err)
	}
	for _, p := range []string{aged, capped} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("entry of unknown liveness removed: %v", err)
		}
	}
}

func TestGoCacheSource_ThePolicyBoundsDefaultToTheWallClock(t *testing.T) {
	b := GoCacheSource{}.bounds(Policy{GoCacheTTLHours: 2})
	if b.UnusedFor != 2*time.Hour || time.Since(b.Now) > time.Minute {
		t.Fatalf("bounds = %+v", b)
	}
}
