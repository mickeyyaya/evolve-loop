package main

import (
	"io"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/cloudcmd"
)

func runCloudCommand(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return cloudcmd.Run(args, stdout, stderr)
}

func init() {
	registerVerb(subcommand{Name: "cloud", Summary: "List the cloud sessions of cloud seats (cloud list [--json])", Group: "agents", Run: runCloudCommand})
}
