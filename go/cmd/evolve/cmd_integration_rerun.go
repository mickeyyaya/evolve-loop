package main

import (
	"context"
	"fmt"
	"io"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const githubRerunAdvice = "integration.main_source is github, so the floor of main runs in GitHub CI. Next: run gh run rerun --failed on the failed run of main."

func rerunVerb(env integrationEnv, args []string, stdout, stderr io.Writer) int {
	var help bool
	var tip, rootFlag string
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--help": &help}).Values(map[string]*string{"--tip": &tip, "--project-root": &rootFlag}).Parse(args)
	if help && err == nil {
		fmt.Fprintln(stdout, integrationRerunUsage)
		return 0
	}
	switch {
	case err != nil:
	case len(operands) > 0:
		err = fmt.Errorf("unexpected operand %q", operands[0])
	case tip != "" && !integrationTip.MatchString(tip):
		err = fmt.Errorf("--tip %q must be a 40-character commit id", tip)
	}
	if err != nil {
		return usageFail(stderr, err, integrationRerunUsage)
	}
	root, rc := env.projectRoot("integration rerun", rootFlag, stderr)
	if rc != 0 {
		return rc
	}
	c := cliIO{stdout: stdout, stderr: stderr}
	ctx := context.Background()
	main, err := mainsource.Resolve(ctx, root)
	if err != nil {
		return c.fail(err)
	}
	if main.Source != policy.MainSourceLocal {
		fmt.Fprintf(stderr, "%s%s\n", integrationPrefix, githubRerunAdvice)
		return exitRefused
	}
	if err := requirePlane("integration rerun", root, main); err != nil {
		return c.fail(err)
	}
	return rerunLocalFloor(env, rerunTarget{root: root, hub: main.Plane, tip: tip}, c)
}

type rerunTarget struct {
	root string
	hub  string
	tip  string
}

func rerunLocalFloor(env integrationEnv, target rerunTarget, c cliIO) int {
	ctx := context.Background()
	root, tip := target.root, target.tip
	if tip == "" {
		head, err := integration.LocalMain{Repo: integration.Repo{Dir: target.hub, Git: env.Git}}.Head(ctx)
		if err != nil {
			return c.fail(err)
		}
		tip = head
	}
	ci := env.localCI(integration.Repo{Dir: env.Root, Git: env.Git}, root, c.stderr)
	rec, coverage, err := ci.Read(tip)
	switch {
	case err != nil:
		return c.fail(err)
	case coverage == integration.Partial:
		return c.fail(fmt.Errorf("the verdict record of %s does not cover the current pack, so there is no red tier to rerun. Next: run evolve integration batch, which runs the tiers that the record lacks", tip))
	case coverage == integration.Absent:
		return c.fail(fmt.Errorf("no verdict record of %s, so there is no red tier to rerun. Next: run evolve integration batch, which makes the first record", tip))
	case rec.Verdict == integration.Green:
		fmt.Fprintf(c.stdout, "%s is green; no tier ran\n", tip)
		return stepExit(env.mainState(ctx, root, tip, c.stderr), c)
	}
	reran, err := ci.RerunRecord(ctx, integration.PR{Tip: tip})
	if err != nil {
		return c.fail(err)
	}
	if err := env.mainState(ctx, root, tip, c.stderr); err != nil {
		return c.fail(err)
	}
	return printRerun(tip, rec.Red[0], reran, c)
}

func stepExit(err error, c cliIO) int {
	if err != nil {
		return c.fail(err)
	}
	return 0
}

func printRerun(tip, redTier string, reran integration.VerdictRecord, c cliIO) int {
	if reran.Verdict == integration.Red {
		fmt.Fprintf(c.stdout, "%s tier %s red\n", tip, reran.Red[0])
		return exitRefused
	}
	fmt.Fprintf(c.stdout, "%s tier %s green\n", tip, redTier)
	return 0
}
