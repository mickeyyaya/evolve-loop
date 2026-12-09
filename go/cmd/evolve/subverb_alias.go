package main

import (
	"fmt"
	"io"
)

type verbRun = func(args []string, stdin io.Reader, stdout, stderr io.Writer) int

const loopStopHelp = `evolve loop stop — Stop a running loop after its current wave

Usage: evolve loop stop [--release | --wait [--timeout D]] [--json] [--project-root P]

Alias: loop-stop (deprecated, hidden, goes in the next release)
`

const contextFillHelp = `evolve context fill — Context-window fill telemetry: correlate (peak fill band vs cycle final verdict)

Usage: evolve context fill correlate [--project-root P=.] [--out PATH] [--json]

Alias: context-fill (deprecated, hidden, goes in the next release)
`

const cycleHealthHelp = `evolve cycle health — 11-signal cycle integrity fingerprint

Usage: evolve cycle health <cycle-N> <workspace>

Alias: cycle-health (deprecated, hidden, goes in the next release)
`

func deprecationNotice(old, successor string) string {
	return fmt.Sprintf("evolve: %q is deprecated and goes in the next release. Use \"evolve %s\".\n", old, successor)
}

func withSubverb(sub, help string, run, fallback verbRun) verbRun {
	return func(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
		if len(args) == 0 || args[0] != sub {
			return fallback(args, stdin, stdout, stderr)
		}
		if len(args) > 1 && isHelpFlag(args[1]) {
			fmt.Fprint(stdout, help)
			return 0
		}
		return run(args[1:], stdin, stdout, stderr)
	}
}

func withDeprecationNotice(c subcommand) subcommand {
	if c.Successor == "" {
		return c
	}
	run, name, successor := c.Run, c.Name, c.Successor
	c.Run = func(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
		fmt.Fprint(stderr, deprecationNotice(name, successor))
		return run(args, stdin, stdout, stderr)
	}
	return c
}
