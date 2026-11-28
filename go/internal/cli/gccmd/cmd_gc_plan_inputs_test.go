package gccmd

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestGCRunDirs_PlansTheChannelSegmentsAndNamesTheEventsRule(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	evolveDir := paths.EvolveDirOf(root)
	gctest.WriteFile(t, paths.PolicyPath(evolveDir), `{"events":{"channels":{"ship":{"ttl_days":1}}}}`)
	dir := filepath.Join(paths.EventChannelsRoot(evolveDir), "ship")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-72 * time.Hour)
	for _, base := range []int64{0, 10} {
		p := filepath.Join(dir, fmt.Sprintf("seg-%020d.ndjson", base))
		if err := os.WriteFile(p, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	pol, err := policy.Load(paths.PolicyPath(evolveDir))
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	failed := newGCRun(context.Background(), true, &stdout, &stderr, testDeps()).runDirs(evolveDir, PlanInputsOf(pol))

	first := filepath.Join(dir, fmt.Sprintf("seg-%020d.ndjson", 0))
	want := fmt.Sprintf("WOULD-DELETE %s (events.channels[\"ship\"].ttl_days)", first)
	if failed || !strings.Contains(stdout.String(), want) {
		t.Errorf("failed=%v stdout=%q stderr=%q, want the line %q", failed, stdout.String(), stderr.String(), want)
	}
	if strings.Contains(stdout.String(), fmt.Sprintf("seg-%020d.ndjson", 10)) {
		t.Errorf("stdout=%q, want the tail segment kept", stdout.String())
	}
}

func TestGCProject_PrintsTheEventsRouteDiagnosticsOnce(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	gctest.FakeGoCache(t)
	withGCProcessHost(t, &fakeGCProcessHost{})
	raw := `{"events":{"channels":{"ship":{"route":"kind=no.such.kind"}}}}`
	if err := os.WriteFile(filepath.Join(projectRoot, ".evolve", "policy.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	newGCRun(context.Background(), true, &stdout, &stderr, testDeps()).project(projectRoot)

	if n := strings.Count(stderr.String(), `ship`); n < 1 || strings.Count(stderr.String(), "no.such.kind") != 1 {
		t.Errorf("stderr = %q, want the ship route diagnostic exactly once", stderr.String())
	}
}
