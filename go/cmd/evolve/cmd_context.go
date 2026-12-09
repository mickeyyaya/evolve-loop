package main

import (
	"os"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/contextcmd"
)

func init() {
	registerVerb(subcommand{Name: "context", Summary: "The cell context index of a phase agent: index | open | fill", Group: "agents", Run: withSubverb("fill", contextFillHelp, runContextFill, contextcmd.New(contextcmd.Deps{Env: os.Getenv}))})
}
