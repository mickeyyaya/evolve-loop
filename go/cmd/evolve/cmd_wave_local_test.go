package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship/landing"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

const localEnforcePolicy = `{"integration":{"main_source":"local"},"fleet":{"integration":{"stage":"enforce"}}}`

var (
	greenHeadCI = wavehealth.CIState{Available: true, Local: true, Status: "completed", Conclusion: "success"}
	redHeadCI   = wavehealth.CIState{Available: true, Local: true, Status: "completed", Conclusion: "failure"}
	noRecordCI  = wavehealth.CIState{Available: true, Local: true, Status: wavehealth.LocalNoRecord}
)

func waveAtLocal(t *testing.T, policyBody string, ci wavehealth.CIState, args ...string) (int, waveEnvelope, *waveHarness) {
	t.Helper()
	p := newWavePlane(t)
	p.write(".evolve/policy.json", policyBody)
	h := newWaveHarness()
	h.mainCI = func(string) wavehealth.CIState { return ci }

	rc := h.run(append([]string{"next", "--json", "--project-root", p.root}, args...)...)

	return rc, decodeWaveEnvelope(t, h.stdout.Bytes()), h
}

func assertWaveRefusedAtLocal(t *testing.T, label string, rc int, e waveEnvelope, h *waveHarness, reason string) {
	t.Helper()
	if rc != cliExitRefused || e.Refused != waveRefusedLocalSource || e.Launched {
		t.Fatalf("%s: rc = %d envelope = %+v; want a %s refusal and no launch", label, rc, e, waveRefusedLocalSource)
	}
	if !strings.Contains(e.Error, reason) {
		t.Errorf("%s: the refusal %q does not name %q", label, e.Error, reason)
	}
	if len(e.Steps) != 0 || len(h.verbs.calls) != 0 {
		t.Errorf("%s: steps %+v, verbs run %v; want no step run", label, e.Steps, h.verbs.calls)
	}
}

func TestWaveNextAtLocalLaunchNeedsAGreenStrongHeadRecord(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		ci     wavehealth.CIState
		reason string
	}{
		"no record of the head":       {noRecordCI, "no green strong verdict record"},
		"a red record of the head":    {redHeadCI, "no green strong verdict record"},
		"an unreadable head record":   {wavehealth.CIState{Local: true}, "no green strong verdict record"},
		"a head the GitHub gate read": {wavehealth.CIState{Available: true, Status: "completed", Conclusion: "success"}, "no green strong verdict record"},
	} {
		for _, args := range [][]string{nil, {"--dry-run"}} {
			rc, e, h := waveAtLocal(t, localPolicy, tc.ci, args...)
			assertWaveRefusedAtLocal(t, name, rc, e, h, tc.reason)
		}
	}
	rc, e, _ := waveAtLocal(t, localPolicy, greenHeadCI)
	if rc != 0 || e.Refused != "" || !e.Launched {
		t.Errorf("a green strong record: rc = %d envelope = %+v; want the wave launched at the stage shadow", rc, e)
	}
}

func TestWaveNextAtLocalRefusesTheStageEnforce(t *testing.T) {
	t.Parallel()
	rc, e, h := waveAtLocal(t, localEnforcePolicy, greenHeadCI)

	assertWaveRefusedAtLocal(t, "enforce with a green head", rc, e, h, "fleet.integration.stage is enforce")
}

func TestWaveNextAtLocalRefusesPROperandsInTheChain(t *testing.T) {
	t.Parallel()
	rc, e, h := waveAtLocal(t, localPolicy, greenHeadCI, "--merge", "812")

	assertWaveRefusedAtLocal(t, "a PR operand with a green head", rc, e, h, "pr merge")
}

func TestWaveNextAtLocalRunsNoPRStepAndNoGitHubVerbInTheChain(t *testing.T) {
	t.Parallel()
	rc, e, h := waveAtLocal(t, localPolicy, greenHeadCI)
	if rc != 0 || !e.Launched {
		t.Fatalf("rc = %d envelope = %+v; want a launch", rc, e)
	}
	for _, call := range h.verbs.calls {
		if call.verb == "pr" {
			t.Errorf("the chain ran %q at local", call)
		}
	}
}

func TestRollbackToTheStageEnforceReEngagesEachLaunchDoorAtLocal(t *testing.T) {
	rc, e, h := waveAtLocal(t, localEnforcePolicy, greenHeadCI)
	assertWaveRefusedAtLocal(t, "wave next", rc, e, h, "enforce")

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(localEnforcePolicy), 0o644); err != nil {
		t.Fatal(err)
	}
	d := wireOrchestratorDeps(root, filepath.Join(root, ".evolve"), io.Discard, routingRun{})
	defer d.closeSignals()
	if !errors.Is(d.refusal(), integration.ErrEnforceAtLocal) {
		t.Errorf("cycle wiring at local with the stage enforce: refusal = %v; want ErrEnforceAtLocal", d.refusal())
	}
	var stderr strings.Builder
	if rc, refused := refuseDeps(d, "evolve loop", &stderr); !refused || rc != exitRoutingRefused {
		t.Errorf("evolve loop: rc = %d, refused = %v; want exitRoutingRefused", rc, refused)
	}
}

func TestRollbackToTheStageEnforceRefusesWaveNextRunFromAUnitWorktree(t *testing.T) {
	t.Parallel()
	h := newUnitOfLocalHub(t, `{}`)
	writeShipPolicy(t, h.j.work.Dir, localEnforcePolicy)

	err := checkWaveMainSource(waveEnv{mainCI: func(string) wavehealth.CIState { return greenHeadCI }}, wavePlaneDirs{root: h.unit}, nil)

	var refusal *waveRefusal
	if !errors.As(err, &refusal) || refusal.code != waveRefusedLocalSource {
		t.Fatalf("err = %v; want the %s refusal, because the plane policy sets the stage enforce and the unit holds no stage key", err, waveRefusedLocalSource)
	}
}

func TestCycleWiringAtLocalAtTheStageShadowIsNotRefused(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(localPolicy), 0o644); err != nil {
		t.Fatal(err)
	}
	d := wireOrchestratorDeps(root, filepath.Join(root, ".evolve"), io.Discard, routingRun{})
	defer d.closeSignals()

	if d.Main.Source != "local" || d.refusal() != nil {
		t.Errorf("Main = %+v, refusal = %v; want the local source and no refusal", d.Main, d.refusal())
	}
}

func spyLandingGit(spy *[]string) landing.Git {
	return func(ctx context.Context, args []string, stdout, stderr io.Writer) (int, error) {
		*spy = append(*spy, strings.Join(args, " "))
		return sysexec.DefaultRunner(ctx, "git", "", args, nil, nil, stdout, stderr)
	}
}

func TestWaveAtLocalLandsTwoLanesWithNoRemoteCall(t *testing.T) {
	t.Parallel()
	j, _ := stepJourney(t, "", testFailOutput)
	missingOrigin := filepath.Join(t.TempDir(), "no-such-origin.git")
	j.work.Git("remote", "add", "origin", missingOrigin)
	j.work.Write(".evolve/wave-goal.md", waveTestStanding+"\n")
	j.work.Write(".evolve/state.json", `{"lastCycleNumber":1836}`)
	start := j.mainHead()

	var spy []string
	lanes := landing.New(spyLandingGit(&spy), func() landing.Streams { return landing.Streams{Stdout: io.Discard, Stderr: io.Discard} }).
		Targeting(landing.HubTarget{
			Plane: func(context.Context) (string, error) { return j.work.Dir, nil },
			Lock:  func(string) (func(), error) { return func() {}, nil },
		})
	landed := []string{start}
	for _, lane := range []string{"cl/lane-one", "cl/lane-two"} {
		j.branch(t, lane, "docs: "+lane, strings.ReplaceAll(lane, "/", "-")+".md", lane+"\n")
		commit := strings.TrimSpace(j.work.Git("rev-parse", lane))
		in := landing.Integration{Branch: "main", CycleBranch: lane, Commit: commit, Binary: "go/evolve", Log: func(string) {}}
		if _, err := lanes.Publish(context.Background(), landing.PushRequest{Branch: "main", Commit: commit}, in); err != nil {
			t.Fatalf("land %s: %v", lane, err)
		}
		if _, err := integration.WriteLaneRecord(filepath.Join(j.evolveDir(), integration.LocalCIDir), commit, []integration.TierResult{{Name: integration.LaneFloorTier, Green: true}}, waveTestClock); err != nil {
			t.Fatal(err)
		}
		landed = append(landed, commit)
		j.work.Git("checkout", "-q", "main")
	}

	if head := j.mainHead(); head != landed[2] {
		t.Fatalf("main = %s, want the second lane %s", head, landed[2])
	}
	if got := strings.Fields(j.work.Git("rev-list", "--first-parent", start+"..main")); !slices.Equal(got, []string{landed[2], landed[1]}) {
		t.Errorf("main moved by %v; want two fast-forward steps %v", got, []string{landed[2], landed[1]})
	}
	if dirty := j.work.Git("status", "--porcelain", "--untracked-files=no"); strings.TrimSpace(dirty) != "" {
		t.Errorf("the plane has tracked changes after the landings: %q", dirty)
	}

	h := newWaveHarness()
	h.mainCI = mainCIFrom(func(ctx context.Context, root string) statusRemote { return statusLocalMainCI(ctx, j.env, root) })
	rc := h.run("next", "--json", "--project-root", j.work.Dir)
	e := decodeWaveEnvelope(t, h.stdout.Bytes())
	if rc != cliExitRefused || e.Refused != waveRefusedLocalSource || e.Launched {
		t.Fatalf("a head with lane records only: rc = %d envelope = %+v; want a refusal, because a lane record is no verdict of the base", rc, e)
	}

	if rc, _, errb := j.run("verify"); rc != 0 {
		t.Fatalf("verify rc = %d: %s", rc, errb)
	}
	h = newWaveHarness()
	h.mainCI = mainCIFrom(func(ctx context.Context, root string) statusRemote { return statusLocalMainCI(ctx, j.env, root) })
	rc = h.run("next", "--json", "--project-root", j.work.Dir)
	if e = decodeWaveEnvelope(t, h.stdout.Bytes()); rc != 0 || !e.Launched {
		t.Fatalf("a head with a green strong record: rc = %d envelope = %+v; want the wave launched", rc, e)
	}

	for _, call := range spy {
		first, _, _ := strings.Cut(call, " ")
		if first == "-C" {
			_, rest, _ := strings.Cut(call, " ")
			_, rest, _ = strings.Cut(rest, " ")
			first, _, _ = strings.Cut(rest, " ")
		}
		if slices.Contains([]string{"push", "fetch", "ls-remote", "pull", "clone"}, first) || strings.Contains(call, "origin") {
			t.Errorf("a lane landing ran a command that reaches a remote: %q", call)
		}
	}
	j.noRemoteCalls(t)
	if _, err := os.Stat(missingOrigin); !os.IsNotExist(err) {
		t.Errorf("the origin path exists after the wave: %v", err)
	}
	if main, err := mainsource.Resolve(context.Background(), j.work.Dir); err != nil || main.Source != "local" {
		t.Errorf("Resolve = %+v, %v; want local", main, err)
	}
}
