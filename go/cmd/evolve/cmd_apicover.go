package main

import (
	"io"

	"github.com/mickeyyaya/evolve-loop/go/internal/apicover"
)

func runApicover(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return apicover.Main(args, stdout, stderr)
}

func init() {
	registerVerb(subcommand{Name: "apicover", Summary: "Measure public-API coverage of Go packages", Group: "check", Run: runApicover})
}
