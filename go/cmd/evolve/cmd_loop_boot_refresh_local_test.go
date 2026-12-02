package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

func hubGit(out string, code int, err error) mainsource.Git {
	return func(_ context.Context, _ string, args ...string) (string, int, error) {
		switch args[0] {
		case "config":
			return out, code, err
		case "worktree":
			return "", 0, nil
		}
		return "", 1, nil
	}
}

func gitStoreDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestHeadShippedVia_ReadsTheHubDeclarationWithNoPolicyParse(t *testing.T) {
	t.Parallel()
	t.Run("a git error of the reader warns and compares with origin", func(t *testing.T) {
		var warn bytes.Buffer

		shipped, err := headShippedVia(context.Background(), hubGit("", 0, errors.New("git missing")), gitStoreDir(t), "abc", &warn)

		if err != nil || !shipped || !strings.Contains(warn.String(), "WARN cannot read the hub declaration") || !strings.Contains(warn.String(), "origin/main") {
			t.Fatalf("shipped=%v err=%v warn=%q; want the pre-S3c origin path (no origin remote means shipped) and one WARN", shipped, err, warn.String())
		}
	})

	t.Run("a conflict of the hub declaration refuses", func(t *testing.T) {
		var warn bytes.Buffer

		shipped, err := headShippedVia(context.Background(), hubGit("local\ngithub\n", 0, nil), gitStoreDir(t), "abc", &warn)

		if !errors.Is(err, mainsource.ErrMainSourceConflict) || shipped || warn.Len() != 0 {
			t.Fatalf("shipped=%v err=%v warn=%q; want the conflict error, never shipped, no WARN", shipped, err, warn.String())
		}
	})

	t.Run("no declaration and no origin remote reads as shipped, as before S3c", func(t *testing.T) {
		var warn bytes.Buffer

		shipped, err := headShippedVia(context.Background(), hubGit("", 1, nil), gitStoreDir(t), "abc", &warn)

		if err != nil || !shipped || warn.Len() != 0 {
			t.Fatalf("shipped=%v err=%v warn=%q; want shipped with no WARN", shipped, err, warn.String())
		}
	})

	t.Run("a head that git cannot resolve is an error naming the compared main", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		var warn bytes.Buffer

		shipped, err := headShippedVia(context.Background(), mainsource.SysGit(), hub.Unit, "deadbeefdeadbeefdeadbeefdeadbeefdeadbeef", &warn)

		if err == nil || shipped {
			t.Fatalf("shipped=%v err=%v; want the merge-base error and never shipped", shipped, err)
		}
	})

	t.Run("a hub that declares github compares with origin main and not with the local main", func(t *testing.T) {
		hub := gittest.NewLocalHub(t)
		hub.Bare.Git("config", "--local", "evolve.mainSource", "github")
		hub.Bare.Git("-C", hub.Unit, "commit", "-q", "--allow-empty", "-m", "past main")
		ahead := hub.Bare.Git("-C", hub.Unit, "rev-parse", "HEAD")
		hub.Bare.Git("-C", hub.Unit, "update-ref", "refs/remotes/origin/main", ahead)
		var warn bytes.Buffer

		shipped, err := headShippedVia(context.Background(), mainsource.SysGit(), hub.Unit, ahead, &warn)

		if err != nil || !shipped {
			t.Fatalf("shipped=%v err=%v; want the commit on origin/main shipped although it is past the local main", shipped, err)
		}
	})
}

func TestHeadShippedVia_AHubThatDeclaresLocalOnlyInTheCommittedPolicyComparesWithTheLocalMain(t *testing.T) {
	t.Parallel()
	hub := gittest.NewLocalHub(t)
	hub.Bare.Git("config", "--local", "--unset", "evolve.mainSource")
	planePolicy := filepath.Join(hub.Plane, ".evolve", "policy.json")
	if err := os.WriteFile(planePolicy, []byte(`{"integration":{"main_source":"local"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	hub.Bare.Git("-C", hub.Plane, "add", ".evolve/policy.json")
	hub.Bare.Git("-C", hub.Plane, "commit", "-q", "-m", "declare local")
	if err := os.WriteFile(planePolicy, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	hub.Bare.Git("-C", hub.Unit, "commit", "-q", "--allow-empty", "-m", "unit work")
	head := hub.Bare.Git("-C", hub.Unit, "rev-parse", "HEAD")
	var warn bytes.Buffer

	shipped, err := headShippedVia(context.Background(), mainsource.SysGit(), hub.Unit, head, &warn)

	if err != nil || shipped || warn.Len() != 0 {
		t.Fatalf("shipped=%v err=%v warn=%q; want a head outside the local main unshipped, because the committed policy declares local", shipped, err, warn.String())
	}
}

func TestBootRefresh_AtLocalWithAPolicyKeyTheBinaryDoesNotKnowRebuildsAndReExecsWithNoRemoteCommand(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	head := hub.Bare.Git("-C", hub.Unit, "rev-parse", "HEAD")
	evolveDir := filepath.Join(hub.Unit, ".evolve")
	for _, root := range []string{hub.Unit, hub.Plane} {
		if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(waveFuturePolicy), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	guard := gittest.GuardRemote(t)
	t.Setenv("PATH", guard.Path())
	swapBinaryCommit(t, "abc123def456")
	spy := swapRefreshSeams(t, head, nil, true, nil, nil, nil)
	swapExecTargetOK(t)
	swapFleetLaneCheck(t, false, nil)
	var stderr bytes.Buffer

	bootBinaryRefresh(loopConfig{ProjectRoot: hub.Unit, EvolveDir: evolveDir}, &stderr)

	if strings.Join(spy.orderLog, ",") != "rebuild,exec" {
		t.Fatalf("boot refresh did %v at a local hub whose policy holds an unknown key, want rebuild then exec; stderr:\n%s", spy.orderLog, stderr.String())
	}
	assertNoRemoteCall(t, guard, "boot refresh")
}
