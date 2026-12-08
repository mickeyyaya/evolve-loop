package gccmd

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
)

func TestRunGC_ADefaultKeepWindowNeverTakesAnEntryLookedUpAnHourAgo(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	cache := t.TempDir()
	t.Setenv("GOCACHE", cache)
	lookedUp := gcSparseCacheEntry(t, cache, "0a/0a01-a", 3e9, 119*time.Minute)
	gctest.WritePolicy(t, projectRoot, `{"go_cache_max_gb":1}`)

	var stdout, stderr bytes.Buffer
	runGCWith([]string{"--only", "cache", "--project-root", projectRoot}, nil, &stdout, &stderr)

	if _, err := os.Stat(lookedUp); err != nil {
		t.Errorf("an entry with an mtime 1h59m old, which a build may have looked up 59 minutes ago, was trimmed: %v", err)
	}
	if want := "younger than 2h0m0s"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr does not name the two-hour default window %q:\n%s", want, stderr.String())
	}
}

func TestRunGC_ACacheOverItsCapEndsUnderItWhenEveryVictimIsPastTheKeepWindow(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	cache := t.TempDir()
	t.Setenv("GOCACHE", cache)
	old := gcSparseCacheEntry(t, cache, "0a/0a01-a", 2e9, 100*time.Minute)
	mid := gcSparseCacheEntry(t, cache, "0b/0b01-a", 2e9, 80*time.Minute)
	fresh := gcSparseCacheEntry(t, cache, "0c/0c01-a", 1e9, 20*time.Minute)
	gctest.WritePolicy(t, projectRoot, `{"go_cache_ttl_hours":24,"go_cache_max_gb":2,"go_cache_keep_minutes":60}`)

	var stdout, stderr bytes.Buffer
	runGCWith([]string{"--only", "cache", "--project-root", projectRoot}, nil, &stdout, &stderr)

	for _, gone := range []string{old, mid} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s survived although it was unused for over an hour and the cache was over its cap: %v", gone, err)
		}
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("an entry used 20 minutes ago was trimmed: %v", err)
	}
	if want := "trimmed 2 go build cache file(s) to fit the 2.00 GB cap (4.00 GB, least recently used first); 1.00 GB remains"; !strings.Contains(stdout.String(), want) {
		t.Errorf("stdout does not report the bytes left %q:\n%s\nstderr=%s", want, stdout.String(), stderr.String())
	}
	if strings.Contains(stderr.String(), "over its") {
		t.Errorf("a cache under its cap was reported over it:\n%s", stderr.String())
	}
}

func TestRunGC_TheKeepWindowOfThePolicyHoldsBackEntriesAndTheWarningNamesIt(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	cache := t.TempDir()
	t.Setenv("GOCACHE", cache)
	held := gcSparseCacheEntry(t, cache, "0a/0a01-a", 3e9, 100*time.Minute)
	gctest.WritePolicy(t, projectRoot, `{"go_cache_max_gb":1,"go_cache_keep_minutes":180}`)

	var stdout, stderr bytes.Buffer
	runGCWith([]string{"--only", "cache", "--project-root", projectRoot}, nil, &stdout, &stderr)

	if _, err := os.Stat(held); err != nil {
		t.Errorf("an entry inside the policy keep window was trimmed: %v", err)
	}
	if want := "younger than 3h0m0s"; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr does not name the keep window %q:\n%s", want, stderr.String())
	}
}
