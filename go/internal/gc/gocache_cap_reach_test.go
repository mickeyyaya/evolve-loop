package gc

import (
	"os"
	"testing"
	"time"
)

func TestTrimGoCache_ACacheOverItsCapEndsAtOrUnderItWhenEveryEntryIsPastTheKeepWindow(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	var paths []string
	for i, age := range []time.Duration{70 * time.Minute, 80 * time.Minute, 90 * time.Minute, 100 * time.Minute} {
		paths = append(paths, checkGoCacheEntryAt(t, dir, "ab/ab0"+string(rune('1'+i))+"-a", 500, now.Add(-age)))
	}
	fresh := checkGoCacheEntryAt(t, dir, "ab/ab09-a", 500, now.Add(-20*time.Minute))
	const capBytes = 1000

	rep := TrimGoCache(dir, GoCacheBounds{Now: now, MaxBytes: capBytes, InUseFor: time.Hour}, os.RemoveAll)

	if rep.RemainingBytes > capBytes {
		t.Errorf("remaining = %d, want at most the %d cap: %+v", rep.RemainingBytes, capBytes, rep)
	}
	if rep.CapFiles != 3 || rep.CapBytes != 1500 {
		t.Errorf("cap trim = %d files / %d bytes, want the 3 least recently used entries: %+v", rep.CapFiles, rep.CapBytes, rep)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("an entry used 20 minutes ago was removed: %v", err)
	}
	if _, err := os.Stat(paths[0]); err != nil {
		t.Errorf("the most recently used entry past the window was removed although the cap was met: %v", err)
	}
}

func TestTrimGoCache_TheKeepWindowIsTheBoundsValueAndAnEntryAtItsEdgeStays(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	edge := checkGoCacheEntryAt(t, dir, "ab/ab01-a", 500, now.Add(-time.Hour))
	past := checkGoCacheEntryAt(t, dir, "ab/ab02-a", 500, now.Add(-time.Hour-time.Second))

	rep := TrimGoCache(dir, GoCacheBounds{Now: now, MaxBytes: 100, InUseFor: time.Hour}, os.RemoveAll)

	if rep.CapFiles != 1 || rep.RemainingBytes != 500 {
		t.Fatalf("report = %+v, want only the entry past the one-hour window removed", rep)
	}
	if _, err := os.Stat(edge); err != nil {
		t.Errorf("entry at the window edge was removed: %v", err)
	}
	if _, err := os.Stat(past); !os.IsNotExist(err) {
		t.Errorf("entry past the window survived: %v", err)
	}
}

func TestTrimGoCache_ALongerKeepWindowSparesEntriesTheDefaultWouldTake(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	kept := checkGoCacheEntryAt(t, dir, "ab/ab01-a", 500, now.Add(-3*time.Hour))

	rep := TrimGoCache(dir, GoCacheBounds{Now: now, UnusedFor: time.Hour, MaxBytes: 100, InUseFor: 4 * time.Hour}, os.RemoveAll)

	if rep.Files != 0 || rep.CapFiles != 0 || rep.RemainingBytes != 500 {
		t.Errorf("report = %+v, want nothing removed inside a four-hour window", rep)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("entry inside the four-hour window was removed: %v", err)
	}
}

var testKeep = Policy{}.GoCacheKeep()

func TestTrimGoCache_AZeroKeepWindowIsACallerErrorThatRemovesNothing(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	old := checkGoCacheEntryAt(t, dir, "ab/ab01-a", 500, now.Add(-72*time.Hour))
	removed := 0

	rep := TrimGoCache(dir, GoCacheBounds{Now: now, UnusedFor: time.Hour, MaxBytes: 1}, func(string) error { removed++; return nil })

	if removed != 0 || rep.Files != 0 || rep.CapFiles != 0 {
		t.Errorf("a bounds value with no keep window removed %d entries: %+v", removed, rep)
	}
	if len(rep.Errors) != 1 || rep.Errors[0] != errNoKeepWindow.Error() {
		t.Errorf("errors = %v, want the single %q", rep.Errors, errNoKeepWindow)
	}
	if _, err := os.Stat(old); err != nil {
		t.Errorf("entry removed: %v", err)
	}
}

func TestTrimGoCache_AnEntryLookedUp59MinutesAgoWithA1h59mMtimeIsNeverACapVictimAtTheDefault(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	kept := checkGoCacheEntryAt(t, dir, "ab/ab01-a", 5000, now.Add(-119*time.Minute))

	rep := TrimGoCache(dir, PolicyGoCacheBounds(Policy{GoCacheMaxGB: 1}, now), os.RemoveAll)
	tight := TrimGoCache(dir, GoCacheBounds{Now: now, MaxBytes: 100, InUseFor: testKeep}, os.RemoveAll)

	if rep.CapFiles != 0 || tight.CapFiles != 0 || tight.RemainingBytes != 5000 {
		t.Errorf("reports = %+v / %+v, want the 1h59m entry kept at the policy default", rep, tight)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Errorf("entry removed: %v", err)
	}
}

func TestGoCacheSourceBounds_TheKeepWindowComesFromThePolicy(t *testing.T) {
	t.Parallel()
	if got := (GoCacheSource{}).bounds(Policy{}).InUseFor; got != 2*time.Hour {
		t.Errorf("default keep window = %v, want 2h", got)
	}
	if got := (GoCacheSource{}).bounds(Policy{GoCacheKeepMinutes: 90}).InUseFor; got != 90*time.Minute {
		t.Errorf("policy keep window = %v, want 90m", got)
	}
}
