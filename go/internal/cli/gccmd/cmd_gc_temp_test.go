package gccmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
)

func TestRunGC_ReapsStalePipelineTempArtifactsPastThePolicyTTL(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	gctest.FakeGoCache(t)
	tmp := t.TempDir()
	stale := filepath.Join(tmp, "acs-cycle1515-bin-2718281828")
	foreign := filepath.Join(tmp, "com.apple.launchd.x")
	for _, p := range []string{stale, foreign} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-48 * time.Hour)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	useTempRoot(t, tmp)
	gctest.WritePolicy(t, projectRoot, `{"temp_ttl_hours":24}`)

	var stdout, stderr bytes.Buffer
	runGCWith([]string{"--dry-run", "--project-root", projectRoot}, nil, &stdout, &stderr)
	if !strings.Contains(stdout.String(), "1 stale pipeline temp artifact(s) would be removed") {
		t.Errorf("--dry-run does not preview the stale artifact:\n%s\nstderr=%s", stdout.String(), stderr.String())
	}
	if _, err := os.Stat(stale); err != nil {
		t.Fatalf("--dry-run removed %s", stale)
	}

	stdout.Reset()
	runGCWith([]string{"--project-root", projectRoot}, nil, &stdout, &stderr)
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale artifact survived `evolve gc`:\n%s\nstderr=%s", stdout.String(), stderr.String())
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Errorf("another program's temp entry was removed: %v", err)
	}
}

func TestRunGC_TempSweepErrorWarnsAndExitsZero(t *testing.T) {
	projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	gctest.FakeGoCache(t)
	missingTmp := filepath.Join(t.TempDir(), "missing-temp-root")
	useTempRoot(t, missingTmp)
	gctest.WritePolicy(t, projectRoot, `{"temp_ttl_hours":24}`)

	var stdout, stderr bytes.Buffer
	code := runGCWith([]string{"--project-root", projectRoot}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, want 0\nstdout=%s\nstderr=%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String(), "evolve gc: WARN: temp sweep:") || !strings.Contains(stderr.String(), missingTmp) {
		t.Errorf("stderr = %q, want a WARN naming %s", stderr.String(), missingTmp)
	}
	if strings.Contains(stderr.String(), "temp error:") {
		t.Errorf("stderr still contains temp error: %q", stderr.String())
	}
}

func TestRunGC_ThePipelineTempSweepReadsItsOwnKeyAndNotTheSharedTempHorizon(t *testing.T) {
	cases := []struct {
		name        string
		policy      string
		only        []string
		wantRemoved bool
	}{
		{"default two hours", `{"temp_ttl_hours":24}`, []string{"--only", "cache"}, true},
		{"own key above the age", `{"temp_ttl_hours":1,"pipeline_temp_ttl_hours":6}`, []string{"--only", "cache"}, false},
		{"own key below the age", `{"temp_ttl_hours":24,"pipeline_temp_ttl_hours":1}`, []string{"--only", "cache"}, true},
		{"full run default two hours", `{"temp_ttl_hours":24}`, nil, true},
		{"full run own key above the age", `{"temp_ttl_hours":1,"pipeline_temp_ttl_hours":6}`, nil, false},
	}
	for _, c := range cases {
		projectRoot, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
		gctest.FakeGoCache(t)
		tmp := t.TempDir()
		artifact := filepath.Join(tmp, "acs-cycle1515-bin-2718281828")
		if err := os.MkdirAll(artifact, 0o755); err != nil {
			t.Fatal(err)
		}
		aged := time.Now().Add(-3 * time.Hour)
		if err := os.Chtimes(artifact, aged, aged); err != nil {
			t.Fatal(err)
		}
		useTempRoot(t, tmp)
		gctest.WritePolicy(t, projectRoot, c.policy)

		var stdout, stderr bytes.Buffer
		runGCWith(append(c.only, "--project-root", projectRoot), nil, &stdout, &stderr)

		_, err := os.Stat(artifact)
		if removed := os.IsNotExist(err); removed != c.wantRemoved {
			t.Errorf("%s: removed=%v, want %v\nstdout=%s\nstderr=%s", c.name, removed, c.wantRemoved, stdout.String(), stderr.String())
		}
	}
}
