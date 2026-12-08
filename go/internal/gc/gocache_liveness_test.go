package gc

import (
	"os"
	"testing"
	"time"
)

func checkGoCacheEntryAt(t *testing.T, dir, rel string, size int64, stamp time.Time) string {
	t.Helper()
	return checkGoCacheEntry(t, dir, rel, size, checkGoCacheNow.Sub(stamp))
}

func TestTrimGoCache_AnEntryOlderThanTheInUseWindowIsTrimmedByItsUseTimeAlone(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	aged := checkGoCacheEntryAt(t, dir, "ab/ab01-a", 10, now.Add(-30*time.Hour))
	lru := checkGoCacheEntryAt(t, dir, "ab/ab02-a", 700, now.Add(-10*time.Hour))
	fresh := checkGoCacheEntryAt(t, dir, "ab/ab03-a", 700, now.Add(-30*time.Minute))

	rep := TrimGoCache(dir, GoCacheBounds{Now: now, InUseFor: testKeep, UnusedFor: 24 * time.Hour, MaxBytes: 800}, os.RemoveAll)

	if rep.Files != 1 || rep.Bytes != 10 || rep.CapFiles != 1 || rep.CapBytes != 700 || len(rep.Errors) != 0 {
		t.Fatalf("report = %+v, want the aged entry trimmed by age and the LRU entry by the cap", rep)
	}
	for _, p := range []string{aged, lru} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s survived: %v", p, err)
		}
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("entry inside the in-use window was removed: %v", err)
	}
}

func TestTrimGoCache_ExactInUseWindowBoundaryIsSparedAtPlanAndRelease(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	exact := now.Add(-testKeep)
	dir := t.TempDir()
	atBoundary := checkGoCacheEntryAt(t, dir, "ab/ab01-a", 500, exact)
	refreshed := checkGoCacheEntryAt(t, dir, "ab/ab02-a", 500, now.Add(-10*time.Hour))
	older := checkGoCacheEntryAt(t, dir, "ab/ab03-a", 500, now.Add(-20*time.Hour))
	remove := func(p string) error {
		if p == older {
			if err := os.Chtimes(refreshed, exact, exact); err != nil {
				return err
			}
		}
		return os.RemoveAll(p)
	}

	rep := TrimGoCache(dir, GoCacheBounds{Now: now, InUseFor: testKeep, MaxBytes: 100}, remove)

	if rep.CapFiles != 1 || rep.CapBytes != 500 {
		t.Fatalf("report = %+v, want only the 20h entry trimmed", rep)
	}
	for _, kept := range []string{atBoundary, refreshed} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("boundary entry %s was removed: %v", kept, err)
		}
	}
}

func TestLeastRecentlyUsedOverCap_AnEntryAtTheExactWindowEdgeIsNotPlanned(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	entries := []goCacheEntry{{shard: "0a", name: "0a01-d", size: 500, mtime: now.Add(-testKeep)}}

	victims := leastRecentlyUsedOverCap(entries, GoCacheBounds{Now: now, InUseFor: testKeep, MaxBytes: 100})

	if len(victims) != 0 {
		t.Errorf("planned %v, want none: an entry at the window edge is in use", victims)
	}
}

func TestTrimGoCache_AnEntryInsideTheInUseWindowIsNeverRemoved(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	young := checkGoCacheEntryAt(t, dir, "ab/ab01-a", 900, now.Add(-testKeep+time.Minute))

	rep := TrimGoCache(dir, GoCacheBounds{Now: now, InUseFor: testKeep, UnusedFor: time.Hour, MaxBytes: 100}, os.RemoveAll)

	if rep.Files != 0 || rep.CapFiles != 0 {
		t.Fatalf("report = %+v, want nothing trimmed", rep)
	}
	if _, err := os.Stat(young); err != nil {
		t.Errorf("entry inside the in-use window was removed: %v", err)
	}
}
