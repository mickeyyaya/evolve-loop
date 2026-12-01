package ship

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
)

func directShip(t *testing.T, class Class, arrange func(opts *Options, r *argvRecorder)) (*argvRecorder, *RunResult, error) {
	t.Helper()
	opts, _, _ := pinOptions(t, class)
	r := newArgvRecorder(opts)
	scriptGreenPost(r)
	r.on("diff --cached --quiet", scriptedCall{exit: 1})
	if arrange != nil {
		arrange(opts, r)
	}
	res := &RunResult{}
	err := shipDirect(context.Background(), opts, res, "cl/unit")
	return r, res, err
}

func shipErrorCode(t *testing.T, err error) core.ShipErrorCode {
	t.Helper()
	se, ok := core.AsShipError(err)
	if !ok {
		t.Fatalf("error %v is not a ShipError", err)
	}
	return se.Code
}

func gitCalls(r *argvRecorder, prefix string) int {
	n := 0
	for _, argv := range r.argvs() {
		if strings.HasPrefix(argv, prefix) {
			n++
		}
	}
	return n
}

func TestShipDirect_ARefusedShipLockStopsBeforeAnyGitCall(t *testing.T) {
	t.Parallel()
	r, _, err := directShip(t, ClassManual, func(opts *Options, _ *argvRecorder) {
		opts.shipLock = func(string) (func(), error) { return nil, errors.New("lock held") }
	})

	if code := shipErrorCode(t, err); code != core.CodeGitIO {
		t.Errorf("code = %s, want %s", code, core.CodeGitIO)
	}
	if len(r.calls) != 0 {
		t.Errorf("git calls after a refused lock: %v", r.argvs())
	}
}

func TestShipDirect_AFailedReleaseStageStopsBeforeTheCommit(t *testing.T) {
	t.Parallel()
	r, _, err := directShip(t, ClassRelease, func(opts *Options, r *argvRecorder) {
		mustWrite(t, filepath.Join(opts.ProjectRoot, "CHANGELOG.md"), "# changes\n")
		r.on("add -- CHANGELOG.md", scriptedCall{exit: 1})
	})

	if code := shipErrorCode(t, err); code != core.CodeGitStageFailed {
		t.Errorf("code = %s, want %s", code, core.CodeGitStageFailed)
	}
	if gitCalls(r, "commit ") != 0 {
		t.Errorf("committed after a failed stage: %v", r.argvs())
	}
}

func TestShipDirect_AStagedExecutableOutsideTheBinDirsStopsBeforeTheCommit(t *testing.T) {
	t.Parallel()
	r, _, err := directShip(t, ClassManual, func(opts *Options, r *argvRecorder) {
		big := filepath.Join(opts.ProjectRoot, "artifact.bin")
		if werr := os.WriteFile(big, make([]byte, binaryStagingMaxBytes+1), 0o755); werr != nil {
			t.Fatal(werr)
		}
		r.on("diff --cached --name-only", scriptedCall{stdout: "artifact.bin\n"})
	})

	if code := shipErrorCode(t, err); code != core.CodeGitStageFailed {
		t.Errorf("code = %s, want %s", code, core.CodeGitStageFailed)
	}
	if gitCalls(r, "commit ") != 0 {
		t.Errorf("committed an executable artifact: %v", r.argvs())
	}
}

func TestShipDirect_NothingStagedEndsCleanWithNoCommitAndNoPush(t *testing.T) {
	t.Parallel()
	r, res, err := directShip(t, ClassManual, func(_ *Options, r *argvRecorder) {
		r.set("diff --cached --quiet", scriptedCall{exit: 0})
	})

	if err != nil || gitCalls(r, "commit ") != 0 || gitCalls(r, "push ") != 0 {
		t.Fatalf("err = %v, argv = %v; want a clean end with no commit and no push", err, r.argvs())
	}
	if !containsLog(*res, "no staged changes to ship") {
		t.Errorf("logs = %v, want the empty-diff line", res.Logs)
	}
}

func TestShipDirect_ACommitPrefixTheGateRefusesStopsBeforeTheCommit(t *testing.T) {
	t.Parallel()
	r, _, err := directShip(t, ClassCycle, func(opts *Options, _ *argvRecorder) {
		manifest := filepath.Join(opts.ProjectRoot, ".evolve", "commit-prefix-scope.json")
		mustMkdir(t, filepath.Dir(manifest))
		mustWrite(t, manifest, "not json")
	})

	if code := shipErrorCode(t, err); code != core.CodeCommitPrefixGate {
		t.Errorf("code = %s, want %s", code, core.CodeCommitPrefixGate)
	}
	if gitCalls(r, "commit ") != 0 {
		t.Errorf("committed past the prefix gate: %v", r.argvs())
	}
}

func TestShipDirect_ABoundTreeThatCannotBeReadStopsBeforeTheCommit(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		reply scriptedCall
		code  core.ShipErrorCode
	}{
		"write-tree fails":     {scriptedCall{err: errors.New("write-tree is down")}, core.CodeGitIO},
		"write-tree is empty":  {scriptedCall{}, core.CodeGitIO},
		"the tree has drifted": {scriptedCall{stdout: pinTree + "\n"}, core.CodeIntegrityTreeDrift},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, _, err := directShip(t, ClassManual, func(opts *Options, r *argvRecorder) {
				opts.internalAuditBoundTreeSHA = pinLaneTree
				r.set("write-tree", tc.reply)
			})

			if err == nil {
				t.Fatalf("shipDirect = nil, want a refusal; argv = %v", r.argvs())
			}
			if shipErrorCode(t, err) != tc.code {
				t.Errorf("code = %s, want %s", shipErrorCode(t, err), tc.code)
			}
			if gitCalls(r, "commit ") != 0 {
				t.Errorf("committed past the tree binding: %v", r.argvs())
			}
		})
	}
}

func TestShipDirect_ACommittedTreeThatDiffersFromTheBoundTreeIsAnIntegrityBreach(t *testing.T) {
	t.Parallel()
	_, res, err := directShip(t, ClassManual, func(opts *Options, r *argvRecorder) {
		opts.internalAuditBoundTreeSHA = pinTree
		r.set("write-tree", scriptedCall{stdout: pinTree + "\n"})
		r.set("rev-parse HEAD^{tree}", scriptedCall{stdout: pinLaneTree + "\n"})
	})

	if code := shipErrorCode(t, err); code != core.CodeIntegrityTreeDrift {
		t.Errorf("code = %s, want %s", code, core.CodeIntegrityTreeDrift)
	}
	if !containsLog(*res, "committed to cl/unit") {
		t.Errorf("logs = %v, want the commit before the breach", res.Logs)
	}
}

func TestShipDirect_AFailedCommitStopsBeforeThePush(t *testing.T) {
	t.Parallel()
	r, _, err := directShip(t, ClassManual, func(opts *Options, _ *argvRecorder) {
		inner := opts.Runner
		opts.Runner = func(ctx context.Context, name, dir string, args, env []string, in io.Reader, stdout, stderr io.Writer) (int, error) {
			if name == "git" && len(args) > 0 && args[0] == "commit" {
				return 1, nil
			}
			return inner(ctx, name, dir, args, env, in, stdout, stderr)
		}
	})

	if code := shipErrorCode(t, err); code != core.CodeGitCommitFailed {
		t.Errorf("code = %s, want %s", code, core.CodeGitCommitFailed)
	}
	if gitCalls(r, "push ") != 0 {
		t.Errorf("pushed after a failed commit: %v", r.argvs())
	}
}
