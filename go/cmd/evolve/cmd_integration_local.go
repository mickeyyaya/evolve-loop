package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const (
	localCIDir                   = "local-ci"
	integrationRecordBranchUsage = "usage: evolve integration record --branch B (--reviewed | --class NAME)"
	integrationRerunUsage        = "usage: evolve integration rerun [--tip SHA] [--project-root P]"
)

func mainSourceOf(projectRoot string) (string, error) {
	hub, err := hubRootOf(context.Background(), projectRoot)
	if err != nil {
		return "", err
	}
	return policyMainSource(hub)
}

func hubRootOf(ctx context.Context, projectRoot string) (string, error) {
	if _, err := os.Stat(filepath.Join(projectRoot, ".git")); err != nil {
		return projectRoot, nil
	}
	plane, err := integration.MainPlane(ctx, integration.Repo{Dir: projectRoot, Git: integration.SysGit()})
	switch {
	case err == nil:
		return plane, nil
	case errors.Is(err, integration.ErrNoPlane):
		return projectRoot, nil
	}
	return "", err
}

func policyMainSource(projectRoot string) (string, error) {
	p, err := policy.Load(filepath.Join(paths.EvolveDirOf(projectRoot), "policy.json"))
	if err != nil {
		return "", err
	}
	return p.IntegrationMainSource()
}

func (e integrationEnv) trainFor(projectRoot string, warn io.Writer) (t integration.Train, err error) {
	source, err := mainSourceOf(projectRoot)
	if err != nil {
		return t, err
	}
	t, _ = e.train(projectRoot, source, warn)
	return t, nil
}

func (e integrationEnv) localCI(repo integration.Repo, projectRoot string) integration.LocalCI {
	evolveDir := paths.EvolveDirOf(projectRoot)
	return integration.LocalCI{
		Repo: repo,
		Dir:  filepath.Join(evolveDir, localCIDir),
		Pack: integration.L2Pack(l2Checkout(repo, evolveDir), e.Run),
	}
}

type trainPorts struct {
	Repo   integration.Repo
	CI     integration.CI
	Main   integration.Main
	Host   integration.PRHost
	Sync   integration.MainSync
	L2     integration.BatchTest
	HeadCI integration.MainCI
	MainCI integration.MainCI
	Runs   *integration.RunLog
}

func (e integrationEnv) trainPorts(projectRoot, source string, warn io.Writer) trainPorts {
	if source == policy.MainSourceLocal {
		return e.localPorts(projectRoot, warn)
	}
	p := e.ports()
	return trainPorts{
		Repo: p.Repo, CI: p.CI, Main: p.Main, Host: integration.GhHost{CI: p.CI}, Sync: integration.FetchSync{Repo: p.Repo},
		L2: e.batchTest(p.Repo, projectRoot, warn), HeadCI: integration.PeekCI{CI: p.CI}, MainCI: p.CI, Runs: p.Runs,
	}
}

func (e integrationEnv) localPorts(projectRoot string, warn io.Writer) trainPorts {
	repo := integration.Repo{Dir: e.Root, Git: e.Git}
	ci := e.localCI(repo, projectRoot)
	main := integration.LocalMain{Repo: repo}
	l2 := e.batchTest(repo, projectRoot, warn)
	l2.Pack = nil
	l2.Composer.Stage = policy.FleetIntegrationEnforce
	return trainPorts{
		Repo: repo, CI: ci, Main: main, Host: integration.RecordHost{Root: e.Root, Main: main}, Sync: integration.LocalSync{Repo: repo},
		L2: l2, MainCI: ci, Runs: integration.NewRunLog(),
	}
}

func recordBranchVerb(env integrationEnv, args []string, stdout, stderr io.Writer) int {
	var help, reviewed bool
	var branch, class string
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--help": &help, "--reviewed": &reviewed}).Values(map[string]*string{"--branch": &branch, "--class": &class}).Parse(args)
	if help && err == nil {
		fmt.Fprintln(stdout, integrationRecordBranchUsage)
		return 0
	}
	switch {
	case err != nil:
	case len(operands) > 0:
		err = fmt.Errorf("unexpected operand %q", operands[0])
	case strings.TrimSpace(branch) == "":
		err = errors.New("--branch must name a branch")
	case reviewed == (class != ""):
		err = errors.New("name exactly one of --reviewed and --class")
	}
	if err != nil {
		return usageFail(stderr, err, integrationRecordBranchUsage)
	}
	c := cliIO{stdout: stdout, stderr: stderr}
	source, err := mainSourceOf(env.Root)
	if err != nil {
		return c.fail(err)
	}
	if source != policy.MainSourceLocal {
		return c.fail(&integration.Refusal{PR: integration.BranchRef(branch), Branch: branch, Reason: "cannot be recorded by branch: integration.main_source is " + source + ", and only the local landing lands a branch-keyed record. Next: record the PR with record-pr."})
	}
	bind, err := recordBinder(env, reviewed, class)
	if err != nil {
		return c.fail(err)
	}
	t, _ := env.train(env.Root, source, stderr)
	path, err := t.RecordBranch(context.Background(), branch, bind)
	if err != nil {
		return c.fail(err)
	}
	fmt.Fprintf(stdout, "recorded branch %s: %s\n", branch, path)
	return 0
}

func (e integrationEnv) peekMainCI(projectRoot, source string) integration.MainCI {
	if source == policy.MainSourceLocal {
		return integration.LocalPeek{CI: e.localCI(integration.Repo{Dir: e.Root, Git: e.Git}, projectRoot)}
	}
	return integration.PeekCI{CI: e.ports().CI}
}
