package main

import (
	"context"
	"errors"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

const statusLocalWorkflow = "local-floor"

func statusMainCI(ctx context.Context, root string) statusRemote {
	source, err := mainSourceOf(root)
	switch {
	case err != nil:
		return statusRemote{Error: err.Error()}
	case source == policy.MainSourceLocal:
		return statusLocalMainCI(ctx, productionIntegrationEnv(root, time.Now()), root)
	}
	return statusGitHubMainCI(ctx, root)
}

func statusLocalMainCI(ctx context.Context, env integrationEnv, root string) statusRemote {
	run := statusCIRun{Workflow: statusLocalWorkflow, Branch: statusMainBranch}
	head, err := integration.LocalMain{Repo: integration.Repo{Dir: root, Git: env.Git}}.Head(ctx)
	if err != nil {
		return statusRemote{Source: policy.MainSourceLocal, Items: []statusCIRun{run}, Error: err.Error()}
	}
	verdict, err := env.peekMainCI(root, policy.MainSourceLocal).Watch(ctx, integration.PR{Tip: head})
	switch {
	case errors.Is(err, integration.ErrRunPending):
		run.Status = wavehealth.LocalNoRecord
	case err != nil:
		return statusRemote{Source: policy.MainSourceLocal, Items: []statusCIRun{run}, Error: err.Error()}
	case verdict == integration.Green:
		run.Status, run.Conclusion = "completed", "success"
	default:
		run.Status, run.Conclusion = "completed", "failure"
	}
	return statusRemote{Available: true, Source: policy.MainSourceLocal, Items: []statusCIRun{run}}
}
