package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/phasecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/treestate"
)

func wantPinnedDiffCall() []string { return treestate.DiffArgs("HEAD") }

func lastGitCall(t *testing.T, git *queuedGit) []string {
	t.Helper()
	if len(git.calls) == 0 {
		t.Fatal("no git call was made")
	}
	return git.calls[len(git.calls)-1]
}

func TestAuditBindingEntry_TreeStateIsTheOnePinnedDigest(t *testing.T) {
	git := useQueuedGit(t, queuedGitReply{stdout: "head1\n"}, queuedGitReply{stdout: "diff --git a/x b/x\n", exit: 1})
	workspace := t.TempDir()
	artifact := filepath.Join(workspace, phasecontract.ArtifactFilename(string(PhaseAudit)))
	if err := os.WriteFile(artifact, []byte("Verdict: PASS\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	entry, err := auditBindingEntry(context.Background(), "/proj", workspace, "", "", VerdictPASS)

	if err != nil {
		t.Fatal(err)
	}
	if got := lastGitCall(t, git); !reflect.DeepEqual(got, wantPinnedDiffCall()) {
		t.Errorf("audit binding ran git %v, want the pinned %v", got, wantPinnedDiffCall())
	}
	if want := batchSHA256("diff --git a/x b/x\n"); entry.TreeStateSHA != want {
		t.Errorf("TreeStateSHA = %s, want the digest of the pinned diff %s", entry.TreeStateSHA, want)
	}
}

func TestAuditBindingEntry_AFailedDigestRefusesTheBinding(t *testing.T) {
	useQueuedGit(t, queuedGitReply{stdout: "head1\n"}, queuedGitReply{exit: 128})

	_, err := auditBindingEntry(context.Background(), "/proj", t.TempDir(), "", "", VerdictPASS)

	var runErr *treestate.RunError
	if !errors.As(err, &runErr) || runErr.ExitCode != 128 {
		t.Errorf("err = %v, want the wrapped treestate.RunError with exit 128", err)
	}
}

func TestPhaseBindings_BuildAndGenericEntriesRunTheOnePinnedDiff(t *testing.T) {
	cases := []struct {
		name   string
		record func(o *Orchestrator, workspace string)
	}{
		{"build", func(o *Orchestrator, ws string) { o.recordBuildBinding(context.Background(), 1, "/proj", ws) }},
		{"generic", func(o *Orchestrator, ws string) {
			o.recordGenericBinding(context.Background(), PhaseScout, bindingInputs{cycle: 1, projectRoot: "/proj", workspace: ws})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			git := useQueuedGit(t, queuedGitReply{stdout: "head1\n"}, queuedGitReply{stdout: "d", exit: 1})
			ledger := &fakeLedger{}

			tc.record(&Orchestrator{ledger: ledger, now: time.Now}, t.TempDir())

			if got := lastGitCall(t, git); !reflect.DeepEqual(got, wantPinnedDiffCall()) {
				t.Errorf("%s binding ran git %v, want the pinned %v", tc.name, got, wantPinnedDiffCall())
			}
			if len(ledger.entries) != 1 || ledger.entries[0].TreeStateSHA != batchSHA256("d") {
				t.Errorf("entries = %+v, want one entry with the digest of the pinned diff", ledger.entries)
			}
		})
	}
}
