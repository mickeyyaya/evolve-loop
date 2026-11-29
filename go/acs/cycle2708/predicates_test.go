//go:build acs

package cycle2708

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	agedRule     = "gocache.age"
	cappedRule   = "gocache.cap"
	sixHundredMB = int64(600 << 20)
)

var fixtureNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

type cacheFile struct {
	rel  string
	size int64
	age  time.Duration
}

func buildCache(t *testing.T, now time.Time, files []cacheFile) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range files {
		p := filepath.Join(dir, filepath.FromSlash(f.rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		fh, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := fh.Truncate(f.size); err != nil {
			t.Fatal(err)
		}
		if err := fh.Close(); err != nil {
			t.Fatal(err)
		}
		mtime := now.Add(-f.age)
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func notHeld(string) (bool, error) { return false, nil }

func trimContext(dir string, pol gc.Policy, held func(string) (bool, error)) gc.CheckContext {
	return gc.CheckContext{
		Policy: pol,
		GoCache: gc.GoCacheSource{
			Dir:  dir,
			Now:  func() time.Time { return fixtureNow },
			Held: held,
		},
	}
}

func goCacheCheck(t *testing.T) gc.Check {
	t.Helper()
	checks, err := gc.SelectChecks("gocache")
	if err != nil || len(checks) != 1 || checks[0].Name() != "gocache" {
		t.Fatalf("SelectChecks(gocache) = %v, %v: the registry does not hold the go cache check", checks, err)
	}
	return checks[0]
}

func scanByRel(t *testing.T, dir string, cc gc.CheckContext) map[string]gc.CheckItem {
	t.Helper()
	items, err := goCacheCheck(t).Scan(context.Background(), cc)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	byRel := map[string]gc.CheckItem{}
	for _, it := range items {
		rel, err := filepath.Rel(dir, it.Subject)
		if err != nil || strings.HasPrefix(rel, "..") {
			t.Fatalf("subject %q is not an entry under the cache %s", it.Subject, dir)
		}
		if _, dup := byRel[filepath.ToSlash(rel)]; dup {
			t.Fatalf("entry %s is listed twice: %+v", rel, items)
		}
		byRel[filepath.ToSlash(rel)] = it
	}
	return byRel
}

func exists(dir, rel string) bool {
	_, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
	return err == nil
}

func wantItem(t *testing.T, got map[string]gc.CheckItem, rel, action, rule string, size int64, age time.Duration) {
	t.Helper()
	it, ok := got[rel]
	if !ok {
		t.Errorf("%s is not listed: %+v", rel, got)
		return
	}
	if it.Action != action || it.Rule != rule {
		t.Errorf("%s: action=%q rule=%q, want action=%q rule=%q", rel, it.Action, it.Rule, action, rule)
	}
	for _, want := range []string{fmt.Sprintf("size=%d", size), "age=" + age.String()} {
		if !strings.Contains(it.Evidence, want) {
			t.Errorf("%s: evidence %q lacks %q", rel, it.Evidence, want)
		}
	}
}

func TestC2708_001_TheAgeRuleListsEachUnusedEntryWithItsSizeAndAge(t *testing.T) {
	dir := buildCache(t, fixtureNow, []cacheFile{
		{"00/0a1b-a", 10, 30 * time.Hour},
		{"ff/ff01-d/payload", 25, 31 * time.Hour},
		{"ab/ab77-a", 10, 3 * time.Hour},
		{"ab/ab78-a", 10, 1 * time.Hour},
		{"trim.txt", 10, 40 * time.Hour},
		{"fuzz/0a1b-a", 10, 40 * time.Hour},
	})
	got := scanByRel(t, dir, trimContext(dir, gc.Policy{GoCacheTTLHours: 24}, notHeld))
	wantItem(t, got, "00/0a1b-a", "remove", agedRule, 10, 30*time.Hour)
	wantItem(t, got, "ff/ff01-d", "remove", agedRule, 25, 31*time.Hour)
	if len(got) != 2 {
		t.Errorf("listed %d entries, want only the 2 past the 24h horizon: %+v", len(got), got)
	}
}

func TestC2708_002_TheCapRuleListsTheLeastRecentlyUsedEntryAndAgeOffListsNoAgeEntry(t *testing.T) {
	dir := buildCache(t, fixtureNow, []cacheFile{
		{"aa/aa01-a", sixHundredMB, 5 * time.Hour},
		{"bb/bb01-a", sixHundredMB, 4 * time.Hour},
		{"cc/cc01-a", 10, 1 * time.Hour},
	})
	got := scanByRel(t, dir, trimContext(dir, gc.Policy{GoCacheMaxGB: 1}, notHeld))
	wantItem(t, got, "aa/aa01-a", "remove", cappedRule, sixHundredMB, 5*time.Hour)
	if len(got) != 1 {
		t.Errorf("listed %d entries, want only the oldest one over the cap: %+v", len(got), got)
	}
}

func TestC2708_003_AnEntryTheAgeRuleTakesIsNeverCountedAgainstTheCap(t *testing.T) {
	dir := buildCache(t, fixtureNow, []cacheFile{
		{"00/0a1b-a", sixHundredMB, 30 * time.Hour},
		{"aa/aa01-a", sixHundredMB, 5 * time.Hour},
	})
	got := scanByRel(t, dir, trimContext(dir, gc.Policy{GoCacheTTLHours: 24, GoCacheMaxGB: 1}, notHeld))
	wantItem(t, got, "00/0a1b-a", "remove", agedRule, sixHundredMB, 30*time.Hour)
	if len(got) != 1 {
		t.Errorf("listed %d entries, want the age victim alone (the rest fits the cap): %+v", len(got), got)
	}
}

func TestC2708_004_AHeldEntryAndAnEntryOfUnknownLivenessAreListedButSpared(t *testing.T) {
	dir := buildCache(t, fixtureNow, []cacheFile{
		{"00/0a1b-a", 10, 30 * time.Hour},
		{"00/0a1c-a", 10, 30 * time.Hour},
		{"00/0a1d-a", 10, 30 * time.Hour},
	})
	held := func(p string) (bool, error) {
		switch filepath.Base(p) {
		case "0a1b-a":
			return true, nil
		case "0a1c-a":
			return false, errors.New("lsof unavailable")
		}
		return false, nil
	}
	cc := trimContext(dir, gc.Policy{GoCacheTTLHours: 24}, held)
	got := scanByRel(t, dir, cc)
	wantItem(t, got, "00/0a1b-a", "spare_held", agedRule, 10, 30*time.Hour)
	wantItem(t, got, "00/0a1c-a", "spare_unknown", agedRule, 10, 30*time.Hour)
	wantItem(t, got, "00/0a1d-a", "remove", agedRule, 10, 30*time.Hour)
	if err := goCacheCheck(t).Apply(context.Background(), cc); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !exists(dir, "00/0a1b-a") || !exists(dir, "00/0a1c-a") {
		t.Errorf("Apply removed a spared entry")
	}
	if exists(dir, "00/0a1d-a") {
		t.Errorf("Apply left the unheld age victim in place")
	}
}

func TestC2708_005_ScanRemovesNothingAndApplyRemovesExactlyTheListedRemoveEntries(t *testing.T) {
	dir := buildCache(t, fixtureNow, []cacheFile{
		{"00/0a1b-a", sixHundredMB, 30 * time.Hour},
		{"aa/aa01-a", sixHundredMB, 5 * time.Hour},
		{"bb/bb01-a", sixHundredMB, 4 * time.Hour},
		{"cc/cc01-a", 10, 1 * time.Hour},
		{"ff/ff01-d/payload", 25, 31 * time.Hour},
		{"README", 10, 50 * time.Hour},
	})
	cc := trimContext(dir, gc.Policy{GoCacheTTLHours: 24, GoCacheMaxGB: 1}, notHeld)
	planned := scanByRel(t, dir, cc)
	if len(planned) != 3 {
		t.Fatalf("planned %d entries, want the 2 age victims and the 1 cap victim: %+v", len(planned), planned)
	}
	for rel := range planned {
		if !exists(dir, rel) {
			t.Fatalf("Scan removed %s", rel)
		}
	}
	if err := goCacheCheck(t).Apply(context.Background(), cc); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	for rel, it := range planned {
		if it.Action == "remove" && exists(dir, rel) {
			t.Errorf("Apply left %s, which Scan listed as remove", rel)
		}
	}
	for _, kept := range []string{"bb/bb01-a", "cc/cc01-a", "README"} {
		if !exists(dir, kept) {
			t.Errorf("Apply removed %s, which Scan did not list", kept)
		}
	}
}

func TestC2708_006_AMissingCacheDirIsAnErrorForScanAndApply(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "absent")
	cc := trimContext(missing, gc.Policy{GoCacheTTLHours: 24}, notHeld)
	if items, err := goCacheCheck(t).Scan(context.Background(), cc); err == nil {
		t.Errorf("Scan of a missing cache returned %+v with no error", items)
	}
	if err := goCacheCheck(t).Apply(context.Background(), cc); err == nil {
		t.Errorf("Apply on a missing cache returned no error")
	}
}

func TestC2708_007_TheDefaultRegistryHoldsTheGoCacheCheck(t *testing.T) {
	var names []string
	for _, c := range gc.DefaultChecks() {
		names = append(names, c.Name())
	}
	if !slices.Contains(names, "gocache") {
		t.Errorf("DefaultChecks = %v, want a gocache check", names)
	}
	if slices.Contains(names, "") || len(slices.Compact(slices.Sorted(slices.Values(names)))) != len(names) {
		t.Errorf("DefaultChecks names are empty or repeated: %v", names)
	}
}

func TestC2708_008_TheGcCheckVerbListsTheCacheEntriesOfTheGoBuildCacheWithTheirRule(t *testing.T) {
	base := time.Now().Truncate(time.Hour)
	cache := buildCache(t, base, []cacheFile{
		{"00/0a1b-a", 10, 30 * time.Hour},
		{"ab/ab78-a", 10, 1 * time.Hour},
	})
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(`{"gc":{"go_cache_ttl_hours":24}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOCACHE", cache)
	var stdout, stderr bytes.Buffer
	deps := gccmd.Deps{PrintVerbJSON: func(_ string, v any, out, _ io.Writer) int {
		if err := json.NewEncoder(out).Encode(v); err != nil {
			return 1
		}
		return 0
	}}
	if rc := gccmd.Run([]string{"check", "--only", "gocache", "--project-root", root, "--json"}, nil, &stdout, &stderr, deps); rc != 0 {
		t.Fatalf("evolve gc check --only gocache rc=%d stderr=%s", rc, stderr.String())
	}
	var rep gc.CheckReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("decode report: %v\n%s", err, stdout.String())
	}
	if len(rep.Checks) != 1 || rep.Checks[0].Name != "gocache" {
		t.Fatalf("report checks = %+v, want the single gocache check", rep.Checks)
	}
	items := rep.Checks[0].Items
	if len(items) != 1 || items[0].Subject != filepath.Join(cache, "00", "0a1b-a") || items[0].Rule != agedRule {
		t.Fatalf("items = %+v, want the one entry past the 24h horizon with rule %s", items, agedRule)
	}
	if !strings.Contains(items[0].Evidence, "size=10") || !strings.Contains(items[0].Evidence, "age=") {
		t.Errorf("evidence = %q, want its size and age", items[0].Evidence)
	}
	if !acsassert.PathExists(filepath.Join(cache, "00", "0a1b-a")) {
		t.Errorf("evolve gc check removed an entry: the check is a preview")
	}
}

func fileDigest(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func TestC2708_009_TheExistingGoCacheTestsAreUnchangedAndPass(t *testing.T) {
	mod := acsassert.GoModuleDir(t)
	pinned := map[string]string{
		"internal/gc/gocache_test.go":               "f327fc7994310c749b73c16cad4807af5727e5a4e55e18d0be63b5178e249e1a",
		"internal/cli/gccmd/cmd_gc_gocache_test.go": "2d6135a30a1b66153a95ccc48f11ee8cb2509fd91f77290cbbfe31fe1ffe2f93",
	}
	for rel, want := range pinned {
		if got := fileDigest(t, filepath.Join(mod, filepath.FromSlash(rel))); got != want {
			t.Errorf("%s changed: sha256 %s, want %s", rel, got, want)
		}
	}
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     mod,
		Package: "./internal/gc",
		Pattern: "^(TestTrimGoCache_|TestGoCacheInUseWindow_|TestLeastRecentlyUsedOverCap_|TestListShard_|TestStatCacheDir_)",
		Names: []string{
			"TestTrimGoCache_RemovesOnlyEntriesUnusedSinceTheCutoff",
			"TestTrimGoCache_TheCapTakesTheLeastRecentlyUsedEntriesUntilTheCacheFits",
			"TestGoCacheInUseWindow_IsTwiceTheGoCommandsMtimeRefreshInterval",
		},
	})
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     mod,
		Package: "./internal/cli/gccmd",
		Pattern: "^(TestRunGC_TrimsGoBuildCacheEntriesUnusedPastThePolicyTTL|TestRunGC_TrimsTheGoBuildCacheToItsCapLeastRecentlyUsedFirst|TestGCGoCache_UsesRemoveAllForExecutableDirsAndSparesHeldOnes)$",
		Names: []string{
			"TestRunGC_TrimsGoBuildCacheEntriesUnusedPastThePolicyTTL",
			"TestRunGC_TrimsTheGoBuildCacheToItsCapLeastRecentlyUsedFirst",
			"TestGCGoCache_UsesRemoveAllForExecutableDirsAndSparesHeldOnes",
		},
	})
}
