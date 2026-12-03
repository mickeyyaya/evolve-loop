package gccmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const goCacheTrimmedCode signalcenter.Code = "HOST_GOCACHE_TRIMMED"

func goCacheTrimSignals(t *testing.T, projectRoot string) []signalcenter.Event {
	t.Helper()
	chunk, err := signalcenter.ReadStream(filepath.Join(projectRoot, ".evolve", signalcenter.StreamFileName), 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("read the project signal stream: %v", err)
	}
	var trims []signalcenter.Event
	for _, e := range chunk.Events {
		if e.Code == goCacheTrimmedCode {
			trims = append(trims, e)
		}
	}
	return trims
}

func goCacheTrimReasons(trims []signalcenter.Event) map[string]string {
	byReason := map[string]string{}
	for _, e := range trims {
		byReason[e.Fields["reason"]] = e.Fields["bytes_removed"]
	}
	return byReason
}

func gcCacheRun(t *testing.T, args ...string) (stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	runGCWith(args, nil, &out, &errb)
	return out.String(), errb.String()
}

func TestGCGoCache_AFakeLsofThatNeverReturnsStillTrimsTheAgedEntryAndSparesTheFreshOne(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	stale, fresh := gctest.FakeGoCache(t)
	gctest.WritePolicy(t, projectRoot, `{"go_cache_ttl_hours":24}`)
	hang := make(chan struct{})
	t.Cleanup(func() { close(hang) })
	var mu sync.Mutex
	lsofCalls := 0
	deps := testDeps()
	real := deps.Exec
	deps.Exec = func(ctx context.Context, name, dir string, args, env []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
		if name == "lsof" {
			mu.Lock()
			lsofCalls++
			mu.Unlock()
			<-hang
			return 0, nil
		}
		return real(ctx, name, dir, args, env, stdin, stdout, stderr)
	}

	done := make(chan int, 1)
	var stdout, stderr bytes.Buffer
	go func() {
		done <- Run([]string{"--only", "cache", "--project-root", projectRoot}, nil, &stdout, &stderr, deps)
	}()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("the cache trim waited on a lsof that never returns")
	}

	mu.Lock()
	defer mu.Unlock()
	if lsofCalls != 0 {
		t.Errorf("the cache trim started lsof %d time(s)", lsofCalls)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("the entry past the TTL survived a host where lsof never returns: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("the entry with a fresh mtime was trimmed: %v", err)
	}
}

func TestGCGoCache_OverTheCapTheLeastRecentlyUsedGoFirstAndNothingUsedInTheLastHourGoes(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	cache := t.TempDir()
	t.Setenv("GOCACHE", cache)
	oldest := gcSparseCacheEntry(t, cache, "0a/0a01-d", 1e9, 20*time.Hour)
	older := gcSparseCacheEntry(t, cache, "0b/0b01-d", 1e9, 10*time.Hour)
	usedHalfHourAgo := gcSparseCacheEntry(t, cache, "0c/0c01-a", 1e9, 30*time.Minute)
	usedTwentyMinutesAgo := gcSparseCacheEntry(t, cache, "0d/0d01-a", 1e9, 20*time.Minute)
	gctest.WritePolicy(t, projectRoot, `{"go_cache_ttl_hours":24,"go_cache_max_gb":1}`)

	_, stderr := gcCacheRun(t, "--only", "cache", "--project-root", projectRoot)

	for _, trimmed := range []string{oldest, older} {
		if _, err := os.Stat(trimmed); !os.IsNotExist(err) {
			t.Errorf("%s survived although the cache was over its cap: %v", trimmed, err)
		}
	}
	for _, kept := range []string{usedHalfHourAgo, usedTwentyMinutesAgo} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("%s was used inside the last hour and must never be trimmed: %v\nstderr=%s", kept, err, stderr)
		}
	}
}

func TestGCGoCache_ATrimSignalsTheBytesItRemovedWithTheReasonTtl(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	stale, _ := gctest.FakeGoCache(t)
	gctest.WritePolicy(t, projectRoot, `{"go_cache_ttl_hours":24}`)

	gcCacheRun(t, "--only", "cache", "--project-root", projectRoot)

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("the stale entry was not trimmed: %v", err)
	}
	trims := goCacheTrimSignals(t, projectRoot)
	if len(trims) != 1 {
		t.Fatalf("got %d %s signal(s), want exactly one for the one trim: %+v", len(trims), goCacheTrimmedCode, trims)
	}
	e := trims[0]
	if e.Module != signalcenter.ModuleHost || e.Fields["reason"] != "ttl" || e.Fields["bytes_removed"] != strconv.Itoa(len("cached output")) {
		t.Errorf("signal = module %q fields %v, want module host, reason ttl, bytes_removed %d", e.Module, e.Fields, len("cached output"))
	}
	if e.Reason == "" {
		t.Errorf("the signal carries no reason text")
	}
}

func TestGCGoCache_ATrimToTheCapSignalsTheBytesItRemovedWithTheReasonCap(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	cache := t.TempDir()
	t.Setenv("GOCACHE", cache)
	oldest := gcSparseCacheEntry(t, cache, "0a/0a01-d", 1e9, 20*time.Hour)
	gcSparseCacheEntry(t, cache, "0b/0b01-d", 1e9, 10*time.Hour)
	gcSparseCacheEntry(t, cache, "0c/0c01-a", 1e9, 5*time.Hour)
	gctest.WritePolicy(t, projectRoot, `{"go_cache_ttl_hours":24,"go_cache_max_gb":2}`)

	gcCacheRun(t, "--only", "cache", "--project-root", projectRoot)

	if _, err := os.Stat(oldest); !os.IsNotExist(err) {
		t.Fatalf("the least recently used entry was not trimmed: %v", err)
	}
	trims := goCacheTrimSignals(t, projectRoot)
	if len(trims) != 1 || trims[0].Fields["reason"] != "cap" || trims[0].Fields["bytes_removed"] != "1000000000" {
		t.Fatalf("signals = %+v, want exactly one with reason cap and bytes_removed 1000000000", trims)
	}
}

func TestGCGoCache_ATrimByBothRulesSignalsOnceForEachReason(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	cache := t.TempDir()
	t.Setenv("GOCACHE", cache)
	gcSparseCacheEntry(t, cache, "0a/0a01-d", 1e9, 30*time.Hour)
	gcSparseCacheEntry(t, cache, "0b/0b01-d", 1e9, 10*time.Hour)
	gcSparseCacheEntry(t, cache, "0c/0c01-a", 1e9, 5*time.Hour)
	gctest.WritePolicy(t, projectRoot, `{"go_cache_ttl_hours":24,"go_cache_max_gb":1}`)

	gcCacheRun(t, "--only", "cache", "--project-root", projectRoot)

	trims := goCacheTrimSignals(t, projectRoot)
	got := goCacheTrimReasons(trims)
	if len(trims) != 2 || got["ttl"] != "1000000000" || got["cap"] != "1000000000" {
		t.Fatalf("signals = %+v, want one per reason: ttl and cap, each with bytes_removed 1000000000", trims)
	}
}

func TestGCGoCache_ARunThatRemovesNothingOrOnlyPreviewsEmitsNoTrimSignal(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	stale, _ := gctest.FakeGoCache(t)
	gctest.WritePolicy(t, projectRoot, `{"go_cache_ttl_hours":24}`)

	gcCacheRun(t, "--dry-run", "--only", "cache", "--project-root", projectRoot)
	if _, err := os.Stat(stale); err != nil {
		t.Fatalf("--dry-run removed the stale entry: %v", err)
	}
	if trims := goCacheTrimSignals(t, projectRoot); len(trims) != 0 {
		t.Errorf("--dry-run emitted %d trim signal(s): %+v", len(trims), trims)
	}

	gctest.WritePolicy(t, projectRoot, `{"go_cache_ttl_hours":96}`)
	gcCacheRun(t, "--only", "cache", "--project-root", projectRoot)
	if _, err := os.Stat(stale); err != nil {
		t.Fatalf("the entry inside a 96h TTL was trimmed: %v", err)
	}
	if trims := goCacheTrimSignals(t, projectRoot); len(trims) != 0 {
		t.Errorf("a run that removed nothing emitted %d trim signal(s): %+v", len(trims), trims)
	}
}

func TestGCGoCache_TheWaveEndGCSignalsItsTrim(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	stale, _ := gctest.FakeGoCache(t)
	gctest.WritePolicy(t, projectRoot, `{"go_cache_ttl_hours":24}`)

	gcCacheRun(t, "--project-root", projectRoot)

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("the full gc did not trim the stale entry: %v", err)
	}
	trims := goCacheTrimSignals(t, projectRoot)
	if len(trims) != 1 || trims[0].Fields["reason"] != "ttl" {
		t.Errorf("signals = %+v, want exactly one with reason ttl", trims)
	}
}

func TestMidWave_ItsCacheTrimSignalsTheBytesAndTheReason(t *testing.T) {
	f := newMidWaveFixture(t)

	out := f.run(t, nil).Run(context.Background())

	if out.Skipped != "" || out.Err != "" {
		t.Fatalf("the run did not complete: %+v", out)
	}
	if !gone(f.staleEntry) {
		t.Fatalf("the mid-wave run did not trim the stale entry")
	}
	trims := goCacheTrimSignals(t, f.root)
	if len(trims) != 1 || trims[0].Fields["reason"] != "ttl" || trims[0].Fields["bytes_removed"] != strconv.Itoa(len("cached output")) {
		t.Errorf("signals = %+v, want exactly one with reason ttl and bytes_removed %d", trims, len("cached output"))
	}
}

func TestGCGoCacheTrimmedCode_IsRegisteredForTheHostModule(t *testing.T) {
	module, ok := signalcenter.IsRegistered(goCacheTrimmedCode)
	if !ok || module != signalcenter.ModuleHost {
		t.Errorf("IsRegistered(%s) = %q, %v, want the host module", goCacheTrimmedCode, module, ok)
	}
	var docs []string
	for _, c := range signalcenter.RegisteredCodes()[signalcenter.ModuleHost] {
		if c.Code == goCacheTrimmedCode {
			docs = append(docs, c.Doc)
		}
	}
	if len(docs) != 1 {
		t.Fatalf("%s is documented %d time(s) in the registry, want once", goCacheTrimmedCode, len(docs))
	}
	for _, want := range []string{"bytes_removed", "reason", "ttl", "cap"} {
		if !strings.Contains(docs[0], want) {
			t.Errorf("the registry doc %q does not name %q", docs[0], want)
		}
	}
}
