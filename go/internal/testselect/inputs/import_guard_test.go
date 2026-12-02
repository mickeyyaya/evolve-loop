package inputs

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const importersListing = `{{.ImportPath}}|{{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}`

var selectionImporters = []string{
	"cmd/evolve",
	"internal/core",
	"internal/phases/audit/ciparitygate",
	"internal/testselect/inputs",
}

func importersOf(t *testing.T, module string, targets ...string) []string {
	t.Helper()
	ctx := context.Background()
	dir, err := sysexec.Output(ctx, sysexec.DefaultRunner, ".", "go", "list", "-m", "-f", "{{.Dir}}")
	if err != nil {
		t.Fatalf("module dir: %v", err)
	}
	out, err := sysexec.Output(ctx, sysexec.DefaultRunner, dir, "go", "list", "-e", "-f", importersListing, "./...")
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	var found []string
	for _, line := range strings.Split(out, "\n") {
		pkg, imports, _ := strings.Cut(line, "|")
		for _, target := range targets {
			if slices.Contains(strings.Fields(imports), module+"/"+target) {
				found = append(found, strings.TrimPrefix(pkg, module+"/"))
				break
			}
		}
	}
	return found
}

func TestSelection_OnlyTheTiersAndTheBuildFloorImportTheSelector(t *testing.T) {
	t.Parallel()

	found := importersOf(t, NewLoader().Module, "internal/testselect", "internal/testselect/inputs")

	for _, pkg := range found {
		if !slices.Contains(selectionImporters, pkg) && !strings.HasPrefix(pkg, "internal/testselect") {
			t.Errorf("%s imports the selector, want only %v: the composed verify, the scan and the wave suite never take a list from it", pkg, selectionImporters)
		}
	}
	if !slices.Contains(found, "cmd/evolve") {
		t.Errorf("importers = %v, want cmd/evolve: the composed re-check records the selection", found)
	}
	if slices.Contains(found, "internal/phases/ship") {
		t.Error("internal/phases/ship imports the selector: the scan keeps its own rule")
	}
}
