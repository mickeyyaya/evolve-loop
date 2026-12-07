package main

import (
	"io"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/landcmd"
)

func runCI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return landcmd.RunCI(args, stdin, stdout, stderr, landDeps())
}

func init() {
	registerVerb(subcommand{Name: "ci", Summary: "Classify red CI runs and watch a CI run: ci classify | watch | darwin-set", Group: "ship", Run: runCI})
}
