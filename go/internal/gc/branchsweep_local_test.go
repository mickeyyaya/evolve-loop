package gc

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

func countingExec(commands *[]string) func(context.Context, string, string, []string, []string, io.Reader, io.Writer, io.Writer) (int, error) {
	return func(_ context.Context, name, _ string, args, _ []string, _ io.Reader, _, _ io.Writer) (int, error) {
		*commands = append(*commands, name+" "+strings.Join(args, " "))
		return 0, nil
	}
}

func TestPlanBranchSweepAtLocalRunsNoRemoteCommand(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	guard := gittest.GuardRemote(t)
	t.Setenv("PATH", guard.Path())
	var execCommands []string

	manifest, err := PlanBranchSweep(context.Background(), BranchSweepOptions{ProjectRoot: hub.Unit, Exec: countingExec(&execCommands)})

	if err != nil || len(manifest.Items) != 0 || manifest.RemoteKept != 0 {
		t.Fatalf("PlanBranchSweep at local = %+v, %v; want an empty manifest, because the remote sweep does not run (S3-D27)", manifest, err)
	}
	if len(execCommands) != 0 {
		t.Fatalf("PlanBranchSweep at local ran %v; want none", execCommands)
	}
	if recorded := guard.Calls(); len(recorded) != 0 {
		t.Fatalf("remote commands ran at local: %q", recorded)
	}
}

func TestPlanBranchSweepRefusesASourceThatDoesNotResolve(t *testing.T) {
	hub := gittest.NewLocalHub(t)
	hub.Bare.Git("config", "--local", "--add", "evolve.mainSource", "github")
	var execCommands []string

	_, err := PlanBranchSweep(context.Background(), BranchSweepOptions{ProjectRoot: hub.Unit, Exec: countingExec(&execCommands)})

	if !errors.Is(err, mainsource.ErrMainSourceConflict) || len(execCommands) != 0 {
		t.Fatalf("PlanBranchSweep = %v, commands %v; want the conflict error of the resolver and no command", err, execCommands)
	}
}
