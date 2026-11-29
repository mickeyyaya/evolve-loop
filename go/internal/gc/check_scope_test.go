package gc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func checkNames(checks []Check) []string {
	names := make([]string, 0, len(checks))
	for _, chk := range checks {
		names = append(names, chk.Name())
	}
	return names
}

func TestCheckScopes_EveryDefaultCheckDeclaresItsScope(t *testing.T) {
	t.Parallel()
	want := map[string]CheckScope{
		"worktrees": ScopeCycle,
		"temp":      ScopeCycle,
		"processes": ScopeCycle,
		"gocache":   ScopeCycle,
		"branches":  ScopeHost,
		"rundirs":   ScopeHost,
	}
	for _, chk := range DefaultChecks() {
		scope, ok := want[chk.Name()]
		if !ok {
			t.Errorf("check %q has no row in the scope table", chk.Name())
			continue
		}
		if chk.Scope() != scope {
			t.Errorf("check %q scope = %q, want %q", chk.Name(), chk.Scope(), scope)
		}
		delete(want, chk.Name())
	}
	if len(want) != 0 {
		t.Errorf("scope table rows without a default check: %v", want)
	}
}

func TestCycleChecks_LeaveOutEveryHostCheck(t *testing.T) {
	t.Parallel()
	got := checkNames(CycleChecks())
	if !slices.Equal(got, []string{"worktrees", "temp", "processes", "gocache"}) {
		t.Fatalf("CycleChecks = %v, want the four cycle-scoped checks and no host check", got)
	}
}

func TestRunCycleChecks_RefuseAnEmptyCycleID(t *testing.T) {
	t.Parallel()
	if _, err := RunCycleChecks(context.Background(), CheckContext{}, ""); !errors.Is(err, ErrCycleIDRequired) {
		t.Fatalf("RunCycleChecks err = %v, want ErrCycleIDRequired", err)
	}
	if err := ApplyCycleChecks(context.Background(), CheckContext{}, ""); !errors.Is(err, ErrCycleIDRequired) {
		t.Fatalf("ApplyCycleChecks err = %v, want ErrCycleIDRequired", err)
	}
}

func scopeTempFixture(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	stale := time.Now().Add(-30 * time.Hour)
	for _, name := range names {
		p := filepath.Join(dir, name)
		writeFile(t, filepath.Join(p, "payload"), "0123456789")
		if err := os.Chtimes(p, stale, stale); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func scopeTempSurvivors(t *testing.T, dir string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*"))
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		names = append(names, filepath.Base(p))
	}
	return names
}

func TestTempCheck_CycleScopeTouchesOnlyEntriesCarryingThisCycleID(t *testing.T) {
	t.Parallel()
	mine := []string{"cycle7-a", "acs7-b", "acs-cycle7-c", "boundary-latency-c7-1234567", "loop-filed-lint-c7-1234567"}
	others := []string{"cycle8-a", "cycle77-a", "acs8-b", "boundary-latency-c8-1234567", "loop-filed-lint-c70-1234567", "go-build1234567", "c71234567890"}
	held := "cycle7-held"
	dir := scopeTempFixture(t, slices.Concat(mine, others, []string{held})...)
	chk := tempCheck{dir: dir, held: func(context.Context) func(string) (bool, error) {
		return func(p string) (bool, error) { return filepath.Base(p) == held, nil }
	}}
	cc := CheckContext{CycleID: "7", Policy: Policy{TempTTLHours: 24}}

	items, err := chk.Scan(context.Background(), cc)
	if err != nil {
		t.Fatal(err)
	}
	var removable []string
	for _, it := range items {
		if it.Action == "remove" {
			removable = append(removable, filepath.Base(it.Subject))
		}
	}
	slices.Sort(removable)
	wantRemovable := slices.Clone(mine)
	slices.Sort(wantRemovable)
	if !slices.Equal(removable, wantRemovable) || len(items) != len(mine)+1 {
		t.Fatalf("Scan items = %+v, want remove for %v and one spare for %s", items, wantRemovable, held)
	}
	if err := chk.Apply(context.Background(), cc); err != nil {
		t.Fatal(err)
	}
	left := scopeTempSurvivors(t, dir)
	slices.Sort(left)
	wantLeft := slices.Concat(others, []string{held})
	slices.Sort(wantLeft)
	if !slices.Equal(left, wantLeft) {
		t.Fatalf("survivors = %v, want %v", left, wantLeft)
	}
}

func TestCycleOnly_ReapPipelineTempRemovesOnlyTheNamedCyclesEntries(t *testing.T) {
	t.Parallel()
	dir := scopeTempFixture(t, "cycle7-mine", "cycle8-theirs", "cycle77-a")
	rep := ReapPipelineTemp(dir, time.Now(), os.RemoveAll, CycleOnly("7"))
	if rep.Entries != 1 {
		t.Fatalf("reaped %d entries, want 1: %+v", rep.Entries, rep)
	}
	left := scopeTempSurvivors(t, dir)
	slices.Sort(left)
	if want := []string{"cycle77-a", "cycle8-theirs"}; !slices.Equal(left, want) {
		t.Fatalf("survivors = %v, want %v", left, want)
	}
}

func TestTempCheck_NoCycleIDKeepsTheHostWideSweep(t *testing.T) {
	t.Parallel()
	dir := scopeTempFixture(t, "cycle7-a", "cycle8-a")
	chk := tempCheck{dir: dir, held: func(context.Context) func(string) (bool, error) {
		return func(string) (bool, error) { return false, nil }
	}}
	if err := chk.Apply(context.Background(), CheckContext{Policy: Policy{TempTTLHours: 24}}); err != nil {
		t.Fatal(err)
	}
	if left := scopeTempSurvivors(t, dir); len(left) != 0 {
		t.Fatalf("survivors = %v, want a host-wide sweep to remove both", left)
	}
}

func scopeCacheContext(t *testing.T, freeBytes uint64, freeErr error) (CheckContext, string, string) {
	t.Helper()
	dir := t.TempDir()
	heldPath := checkGoCacheEntry(t, dir, "ab/ab01-a", 2, 30*time.Hour)
	freePath := checkGoCacheEntry(t, dir, "ab/ab02-a", 3, 31*time.Hour)
	held := func(p string) (bool, error) { return p == heldPath, nil }
	cc := checkGoCacheContext(dir, Policy{GoCacheTTLHours: 24, CacheTrimFreeGB: 10}, held)
	cc.CycleID = "7"
	cc.GoCache.DiskFree = func(string) (uint64, error) { return freeBytes, freeErr }
	return cc, heldPath, freePath
}

func existsAll(paths ...string) []bool {
	out := make([]bool, len(paths))
	for i, p := range paths {
		_, err := os.Stat(p)
		out[i] = err == nil
	}
	return out
}

func TestGoCacheCheck_CycleScopeTrimsOnlyWhileDiskFreeIsUnderTheFloor(t *testing.T) {
	t.Parallel()
	const gb = uint64(1e9)
	floor := Policy{CacheTrimFreeGB: 10}.CacheTrimFreeBytes()
	cases := []struct {
		name      string
		free      uint64
		freeErr   error
		wantItems int
		wantKept  []bool
	}{
		{"under the floor", 2 * gb, nil, 2, []bool{true, false}},
		{"just under the floor", floor - 1, nil, 2, []bool{true, false}},
		{"at the floor", floor, nil, 0, []bool{true, true}},
		{"above the floor", 50 * gb, nil, 0, []bool{true, true}},
		{"free space unreadable", 50 * floor, errors.New("statfs failed"), 2, []bool{true, false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cc, heldPath, freePath := scopeCacheContext(t, tc.free, tc.freeErr)
			items, err := (gocacheCheck{}).Scan(context.Background(), cc)
			if err != nil || len(items) != tc.wantItems {
				t.Fatalf("Scan = %+v, %v, want %d items", items, err, tc.wantItems)
			}
			if err := (gocacheCheck{}).Apply(context.Background(), cc); err != nil {
				t.Fatal(err)
			}
			if got := existsAll(heldPath, freePath); !slices.Equal(got, tc.wantKept) {
				t.Fatalf("held and free entry exist = %v, want %v", got, tc.wantKept)
			}
		})
	}
}

func TestGoCacheCheck_CycleScopeProbesTheCacheDirectory(t *testing.T) {
	t.Parallel()
	cc, _, _ := scopeCacheContext(t, 2<<30, nil)
	var probed []string
	cc.GoCache.DiskFree = func(p string) (uint64, error) {
		probed = append(probed, p)
		return 0, nil
	}
	if _, err := (gocacheCheck{}).Scan(context.Background(), cc); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(probed, []string{cc.GoCache.Dir}) {
		t.Fatalf("disk free probed %v, want the cache dir %s", probed, cc.GoCache.Dir)
	}
}

func TestGoCacheCheck_HostRunTrimsWithoutReadingDiskFree(t *testing.T) {
	t.Parallel()
	cc, heldPath, freePath := scopeCacheContext(t, 50<<30, nil)
	cc.CycleID = ""
	if err := (gocacheCheck{}).Apply(context.Background(), cc); err != nil {
		t.Fatal(err)
	}
	if got := existsAll(heldPath, freePath); !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("held and free entry exist = %v, want the host run to trim at any free space", got)
	}
}

func TestGoCacheCheck_CycleScopeWithoutAFloorOrASourceTrims(t *testing.T) {
	t.Parallel()
	cc, heldPath, freePath := scopeCacheContext(t, 50<<30, nil)
	cc.Policy.CacheTrimFreeGB = 0
	if err := (gocacheCheck{}).Apply(context.Background(), cc); err != nil {
		t.Fatal(err)
	}
	if got := existsAll(heldPath, freePath); !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("held and free entry exist = %v, want a trim when no floor is set", got)
	}
	cc, heldPath, freePath = scopeCacheContext(t, 50<<30, nil)
	cc.GoCache.DiskFree = nil
	if err := (gocacheCheck{}).Apply(context.Background(), cc); err != nil {
		t.Fatal(err)
	}
	if got := existsAll(heldPath, freePath); !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("held and free entry exist = %v, want a trim when no disk probe is set", got)
	}
}

func TestCycleEnd_EntryPointTrimsCacheAndTempOfThisCycleOnly(t *testing.T) {
	hub, _, _ := newLandingFixture(t)
	tmp := scopeTempFixture(t, "cycle7-mine", "cycle8-theirs")
	t.Setenv("TMPDIR", tmp)
	cc, heldPath, freePath := scopeCacheContext(t, 2<<30, nil)
	cc.ProjectRoot = hub.Dir
	cc.EvolveDir = filepath.Join(hub.Dir, ".evolve")
	cc.CycleID = ""
	cc.Policy.TempTTLHours = 24
	cc.Processes.Reaper.Signal = func(int, syscall.Signal) error { return nil }

	report, err := RunCycleChecks(context.Background(), cc, "7")
	if err != nil {
		t.Fatalf("RunCycleChecks: %v", err)
	}
	if got := strings.Join(checkResultNames(report), ","); got != "worktrees,temp,processes,gocache" {
		t.Fatalf("report checks = %s, want the cycle subset only", got)
	}
	assertCycleReportItems(t, report, tmp)
	if err := ApplyCycleChecks(context.Background(), cc, "7"); err != nil {
		t.Fatalf("ApplyCycleChecks: %v", err)
	}
	if got := existsAll(heldPath, freePath); !slices.Equal(got, []bool{true, false}) {
		t.Fatalf("held and free cache entry exist = %v, want the held entry kept", got)
	}
	if left := scopeTempSurvivors(t, tmp); !slices.Equal(left, []string{"cycle8-theirs"}) {
		t.Fatalf("temp survivors = %v, want only the other cycle's entry", left)
	}
}

func assertCycleReportItems(t *testing.T, report CheckReport, tmp string) {
	t.Helper()
	var temp, cache []string
	for _, r := range report.Checks {
		for _, it := range r.Items {
			switch r.Name {
			case "temp":
				temp = append(temp, it.Subject)
			case "gocache":
				cache = append(cache, it.Subject)
			}
		}
	}
	if want := []string{filepath.Join(tmp, "cycle7-mine")}; !slices.Equal(temp, want) {
		t.Fatalf("report temp items = %v, want only this cycle's entry %v", temp, want)
	}
	if len(cache) != 2 {
		t.Fatalf("report cache items = %v, want 2 while disk free is under the floor", cache)
	}
}

func checkResultNames(report CheckReport) []string {
	names := make([]string, 0, len(report.Checks))
	for _, r := range report.Checks {
		names = append(names, r.Name)
	}
	return names
}

func TestApplyCycleChecks_WrapTheFailingCheckError(t *testing.T) {
	hub, _, _ := newLandingFixture(t)
	cc := CheckContext{ProjectRoot: hub.Dir, EvolveDir: filepath.Join(hub.Dir, ".evolve")}
	err := ApplyCycleChecks(context.Background(), cc, "7")
	if !errors.Is(err, ErrProcessSenderMissing) {
		t.Fatalf("ApplyCycleChecks err = %v, want ErrProcessSenderMissing wrapped", err)
	}
	if err == ErrProcessSenderMissing {
		t.Fatalf("ApplyCycleChecks err = %v, want the sentinel wrapped with the failing check", err)
	}
	if got, want := errors.Unwrap(err), ErrProcessSenderMissing; got != want {
		t.Fatalf("Unwrap = %v, want %v", got, want)
	}
}
