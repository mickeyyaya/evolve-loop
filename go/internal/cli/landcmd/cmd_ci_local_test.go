package landcmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciwatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
)

const countingGH = `#!/bin/sh
D=$(dirname "$0")
echo "$*" >> "$D/calls"
case "$*" in
"pr view 5 --json headRefOid,baseRefName") echo '{"headRefOid":"HEAD","baseRefName":"main"}';;
"api repos/{owner}/{repo}/compare/"*) echo '{"status":"ahead","merge_base_commit":{"sha":"BASE"},"files":[{"filename":"a.go"}]}';;
"run list "*) echo '[]';;
*) exit 1;;
esac
`

func installCountingGH(t *testing.T) (calls func() string) {
	t.Helper()
	t.Setenv(ipcenv.PhaseKey, "")
	t.Setenv(ipcenv.DispatchDepthKey, "")
	bin := t.TempDir()
	script := strings.NewReplacer("HEAD", strings.Repeat("a", 40), "BASE", strings.Repeat("b", 40)).Replace(countingGH)
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() string {
		raw, _ := os.ReadFile(filepath.Join(bin, "calls"))
		return string(raw)
	}
}

func classifyRoot(t *testing.T) string {
	t.Helper()
	root := e3PolicyRoot(t, "")
	if err := os.MkdirAll(filepath.Join(root, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go", "go.mod"), []byte("module example.com/m\n\ngo 1.23\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func localDeps(ci integration.LocalCI, fail func(string)) Deps {
	deps := testDeps()
	deps.LocalCI = func(string, io.Writer) (integration.LocalCI, bool, error) {
		fail("the local seam was read")
		return ci, true, nil
	}
	return deps
}

func TestCIClassifyShaAtLocalReadsVerdictRecords(t *testing.T) {
	calls := installCountingGH(t)
	h := newLocalHub(t, &floorTier{output: alwaysRed})
	h.commit(t, "a.txt")
	head := h.commit(t, "b.txt")
	for _, sha := range h.commits {
		h.record(t, sha)
	}
	root := classifyRoot(t)
	var stdout, stderr bytes.Buffer

	code := RunCI([]string{"classify", "sha:" + head, "--project-root", root}, nil, &stdout, &stderr, localDeps(h.ci, func(string) {}))

	if code != exitOK || !strings.Contains(stdout.String(), "retry-safe: yes") {
		t.Fatalf("exit = %d, want %d; stdout %q stderr %q", code, exitOK, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "pre-existing\t"+redPkg+"\t"+redName+"\tbase-red") {
		t.Errorf("stdout = %q, want %s.%s labelled pre-existing from the parent record", stdout.String(), redPkg, redName)
	}
	if got := calls(); got != "" {
		t.Errorf("gh was called: %q", got)
	}
}

func TestCIClassifyShaAtLocalGivesFlakeEvidenceOnAGreenRerunOfAnUntouchedKey(t *testing.T) {
	calls := installCountingGH(t)
	test := &floorTier{output: func(call int) (string, bool) {
		if call == 1 {
			return alwaysGreen(call)
		}
		if call == 2 {
			return alwaysRed(call)
		}
		return alwaysGreen(call)
	}}
	h := newLocalHub(t, test)
	h.commit(t, "a.txt")
	head := h.commit(t, "b.txt")
	h.record(t, h.commits[0])
	h.record(t, head)
	root := classifyRoot(t)
	var stdout, stderr bytes.Buffer

	code := RunCI([]string{"classify", "sha:" + head, "--rerun", "--project-root", root}, nil, &stdout, &stderr, localDeps(h.ci, func(string) {}))

	if !strings.Contains(stdout.String(), "flake-evidence\t"+redPkg+"\t"+redName+"\trerun-green") {
		t.Errorf("exit %d stdout %q stderr %q, want %s.%s labelled flake-evidence from the green rerun", code, stdout.String(), stderr.String(), redPkg, redName)
	}
	if test.calls != 3 {
		t.Errorf("the test tier ran %d times, want 3: the base record, the red head and the rerun", test.calls)
	}
	if got := calls(); got != "" {
		t.Errorf("gh was called: %q", got)
	}
}

func TestCIClassifyShaAtLocalWithNoRecordIsRefused(t *testing.T) {
	calls := installCountingGH(t)
	h := newLocalHub(t, &floorTier{output: alwaysGreen})
	head := h.commit(t, "a.txt")
	var stdout, stderr bytes.Buffer

	code := RunCI([]string{"classify", "sha:" + head, "--project-root", classifyRoot(t)}, nil, &stdout, &stderr, localDeps(h.ci, func(string) {}))

	if code != exitRefused || !strings.Contains(stderr.String(), "no CI run for target") || calls() != "" {
		t.Errorf("exit %d stderr %q calls %q, want a refusal that names the missing run and no gh call", code, stderr.String(), calls())
	}
}

func TestLocalRunsCallNoGHInAnyMethod(t *testing.T) {
	calls := installCountingGH(t)
	h := newLocalHub(t, &floorTier{output: redThenGreen})
	h.commit(t, "a.txt")
	head := h.commit(t, "b.txt")
	h.record(t, head)
	src := NewLocalRuns(h.ci)
	ctx := context.Background()

	ch, err := src.Resolve(ctx, ciwatch.Target{Kind: ciwatch.TargetSHA, Value: head})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = src.LatestRunOn(ctx, head)
	_, _ = src.MainRunsBefore(ctx, time.Now(), 5)
	_, _ = src.RerunFailed(ctx, ch.Run.RunID, ch.Run.Attempt, time.Second, time.Second)

	if got := calls(); got != "" {
		t.Errorf("gh was called: %q", got)
	}
}

func TestCIClassifyPRTargetAtLocalStillReadsGitHub(t *testing.T) {
	calls := installCountingGH(t)
	h := newLocalHub(t, &floorTier{output: alwaysGreen})
	var stdout, stderr bytes.Buffer
	read := false

	RunCI([]string{"classify", "pr:5", "--project-root", classifyRoot(t)}, nil, &stdout, &stderr, localDeps(h.ci, func(string) { read = true }))

	if read {
		t.Error("a pr target read the local seam")
	}
	if got := calls(); !strings.Contains(got, "pr view 5") {
		t.Errorf("gh calls = %q, want the pr view of the release PR", got)
	}
}

func TestCIClassifyShaAtGitHubSourceStillReadsGitHub(t *testing.T) {
	calls := installCountingGH(t)
	deps := testDeps()
	deps.LocalCI = func(string, io.Writer) (integration.LocalCI, bool, error) { return integration.LocalCI{}, false, nil }
	var stdout, stderr bytes.Buffer

	RunCI([]string{"classify", "sha:" + strings.Repeat("a", 40), "--project-root", classifyRoot(t)}, nil, &stdout, &stderr, deps)

	if got := calls(); got == "" {
		t.Error("a sha target at the github source made no gh call")
	}
}

func TestCIClassifyShaWithAnUnreadableSourceIsAnIOError(t *testing.T) {
	calls := installCountingGH(t)
	deps := testDeps()
	deps.LocalCI = func(string, io.Writer) (integration.LocalCI, bool, error) {
		return integration.LocalCI{}, false, errors.New("source unreadable")
	}
	var stdout, stderr bytes.Buffer

	code := RunCI([]string{"classify", "sha:" + strings.Repeat("a", 40), "--project-root", classifyRoot(t)}, nil, &stdout, &stderr, deps)

	if code != exitIO || !strings.Contains(stderr.String(), "source unreadable") || calls() != "" {
		t.Errorf("exit %d stderr %q calls %q, want exit %d, the cause and no gh call", code, stderr.String(), calls(), exitIO)
	}
}
