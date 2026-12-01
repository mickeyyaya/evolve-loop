package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const integrationMainSourceUsage = "usage: evolve integration main-source set <github|local> [--project-root P]"

func mainSourceVerb(env integrationEnv, args []string, stdout, stderr io.Writer) int {
	var help bool
	var rootFlag string
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--help": &help}).Values(map[string]*string{"--project-root": &rootFlag}).Parse(args)
	if help && err == nil {
		fmt.Fprintln(stdout, integrationMainSourceUsage)
		return 0
	}
	value, err := mainSourceOperand(operands, err)
	if err != nil {
		return usageFail(stderr, err, integrationMainSourceUsage)
	}
	root, rc := env.projectRoot("integration main-source", rootFlag, stderr)
	if rc != 0 {
		return rc
	}
	ctx := context.Background()
	c := cliIO{stdout: stdout, stderr: stderr}
	if err := mainsource.SetHubDeclaration(ctx, mainsource.SysGit(), root, value); err != nil {
		return c.fail(err)
	}
	main, err := mainsource.Resolve(ctx, root)
	if err != nil {
		return c.fail(err)
	}
	fmt.Fprintf(stdout, "integration.main_source is %s\n", main.Source)
	return 0
}

func mainSourceOperand(operands []string, parseErr error) (string, error) {
	switch {
	case parseErr != nil:
		return "", parseErr
	case len(operands) != 2 || operands[0] != "set":
		return "", errors.New("name set and one value")
	case operands[1] != policy.MainSourceGitHub && operands[1] != policy.MainSourceLocal:
		return "", fmt.Errorf("value %q must be github or local", operands[1])
	}
	return operands[1], nil
}
