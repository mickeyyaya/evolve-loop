package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
)

const integrationWithdrawUsage = "usage: evolve integration withdraw --branch B --reason R [--landing SHA] [--project-root P]"

func withdrawVerb(env integrationEnv, args []string, stdout, stderr io.Writer) int {
	var help bool
	var branch, reason, landing, rootFlag string
	operands, err := cmdutil.Flags().Bools(map[string]*bool{"--help": &help}).Values(map[string]*string{
		"--branch":       &branch,
		"--reason":       &reason,
		"--landing":      &landing,
		"--project-root": &rootFlag,
	}).Parse(args)
	if help && err == nil {
		fmt.Fprintln(stdout, integrationWithdrawUsage)
		return 0
	}
	switch {
	case err != nil:
	case len(operands) > 0:
		err = fmt.Errorf("unexpected operand %q", operands[0])
	case strings.TrimSpace(branch) == "":
		err = errors.New("--branch must name a branch")
	case strings.TrimSpace(reason) == "":
		err = errors.New("--reason must state why the record is withdrawn")
	}
	if err != nil {
		return usageFail(stderr, err, integrationWithdrawUsage)
	}
	root, rc := env.projectRoot("integration withdraw", rootFlag, stderr)
	if rc != 0 {
		return rc
	}
	path, err := integration.WithdrawBranch(root, branch, reason, landing)
	if err != nil {
		return cliIO{stdout: stdout, stderr: stderr}.fail(err)
	}
	fmt.Fprintf(stdout, "withdrew branch %s: %s\n", branch, path)
	return 0
}
