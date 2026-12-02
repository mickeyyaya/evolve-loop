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

const githubVerifyAdvice = "integration.main_source is github, so the floor of main runs in GitHub CI. Next: read the CI of origin/main with evolve ci classify."

func sameResolvedPath(a, b string) bool {
	return resolvedPath(a) == resolvedPath(b)
}

func requirePlane(op, root string, main mainsource.Main) error {
	if sameResolvedPath(root, main.Plane) {
		return nil
	}
	return fmt.Errorf("%s reads the records and the stop of the plane %s, and --project-root is %s. Next: run it with --project-root %s", op, main.Plane, root, main.Plane)
}

func verifyVerb(env integrationEnv, args []string, stdout, stderr io.Writer) int {
	var help bool
	var tip, rootFlag string
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--help": &help}).Values(map[string]*string{"--tip": &tip, "--project-root": &rootFlag}).Parse(args)
	if help && err == nil {
		fmt.Fprintln(stdout, integrationVerifyUsage)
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
		return usageFail(stderr, err, integrationVerifyUsage)
	}
	root, rc := env.projectRoot("integration verify", rootFlag, stderr)
	if rc != 0 {
		return rc
	}
	c := cliIO{stdout: stdout, stderr: stderr}
	main, err := mainsource.Resolve(context.Background(), root)
	if err != nil {
		return c.fail(err)
	}
	if main.Source != policy.MainSourceLocal {
		fmt.Fprintf(stderr, "%s%s\n", integrationPrefix, githubVerifyAdvice)
		return exitRefused
	}
	if err := requirePlane("integration verify", root, main); err != nil {
		return c.fail(err)
	}
	return verifyLocalFloor(env, verifyTarget{root: root, tip: tip}, c)
}

type verifyTarget struct {
	root string
	tip  string
}

func verifyLocalFloor(env integrationEnv, target verifyTarget, c cliIO) int {
	ctx := context.Background()
	repo := integration.Repo{Dir: target.root, Git: env.Git}
	tip := target.tip
	if tip == "" {
		head, err := integration.LocalMain{Repo: repo}.Head(ctx)
		if err != nil {
			return c.fail(err)
		}
		tip = head
	}
	ci := env.localCI(repo, target.root, c.stderr)
	rec, err := ci.Record(ctx, integration.PR{Tip: tip})
	if err != nil {
		return c.fail(err)
	}
	if err := env.mainState(ctx, target.root, tip, c.stderr); err != nil {
		return c.fail(err)
	}
	if rec.Verdict == integration.Red {
		fmt.Fprintf(c.stdout, "%s tier %s red\n", tip, rec.Red[0])
		return exitRefused
	}
	fmt.Fprintf(c.stdout, "%s is green\n", tip)
	return 0
}
