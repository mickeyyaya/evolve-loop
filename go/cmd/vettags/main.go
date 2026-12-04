// Command vettags vets every custom build tag set derived from the module's Go files.
// See docs/architecture/packages/cmd-vettags.md.
package main

import (
	"os"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
)

var exitProcess = os.Exit

func main() {
	exitProcess(ciparity.VetTagsMain(os.Args[1:], os.Stdout, os.Stderr))
}
