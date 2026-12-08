package ship

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"slices"
	"strings"
	"testing"
)

const (
	dispositionEntry  = "entry"
	dispositionNoShip = "no-ship"
)

var entryRows = map[string]string{
	"Run":                       dispositionEntry,
	"Phase.Run":                 dispositionEntry,
	"LandPrefixes":              dispositionNoShip,
	"PlanLanding":               dispositionNoShip,
	"ReuseScanOnSameTree":       dispositionNoShip,
	"RunRepoContractPack":       dispositionNoShip,
	"RunRepoContractFastPack":   dispositionNoShip,
	"FastSelections":            dispositionNoShip,
	"HeavySelections":           dispositionNoShip,
	"PackSelectionDigest":       dispositionNoShip,
	"PromoteLanded":             dispositionNoShip,
	"Class.IsValid":             dispositionNoShip,
	"WithPaths":                 dispositionNoShip,
	"Phase.StageEvidenceWired":  dispositionNoShip,
	"Phase.Name":                dispositionNoShip,
	"Phase.MainCIWired":         dispositionNoShip,
	"Phase.MainCIFetcher":       dispositionNoShip,
	"Phase.HasCredentialSource": dispositionNoShip,
	"HostCredentialSource":      dispositionNoShip,
	"New":                       dispositionNoShip,
	"NewWithDefaultRunner":      dispositionNoShip,
	"NewWithDefaultRunnerStage": dispositionNoShip,
	"PluginVersion":             dispositionNoShip,
	"IntegrityError.Error":      dispositionNoShip,
	"IntegrityError.Unwrap":     dispositionNoShip,
}

func exportedEntries(t *testing.T) []string {
	t.Helper()
	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", func(info fs.FileInfo) bool {
		return !strings.HasSuffix(info.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	var entries []string
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.IsExported() {
					if key, keep := entryKey(fn); keep {
						entries = append(entries, key)
					}
				}
			}
		}
	}
	slices.Sort(entries)
	return entries
}

func entryKey(fn *ast.FuncDecl) (string, bool) {
	if fn.Recv == nil {
		return fn.Name.Name, true
	}
	recv := fn.Recv.List[0].Type
	if star, ok := recv.(*ast.StarExpr); ok {
		recv = star.X
	}
	ident, ok := recv.(*ast.Ident)
	if !ok || !ident.IsExported() {
		return "", false
	}
	return ident.Name + "." + fn.Name.Name, true
}

func TestEveryExportedShipFunctionHasAnEntryDisposition(t *testing.T) {
	t.Parallel()
	found := exportedEntries(t)

	for _, key := range found {
		if _, ok := entryRows[key]; !ok {
			t.Errorf("exported function %s of package ship has no entry row; mark it entry when it runs a ship, else no-ship", key)
		}
	}
	for key := range entryRows {
		if !slices.Contains(found, key) {
			t.Errorf("the entry row %s names no exported function of package ship; delete the stale row", key)
		}
	}
	entries := 0
	for _, disposition := range entryRows {
		if disposition == dispositionEntry {
			entries++
		}
	}
	if entries != 2 {
		t.Errorf("%d entry rows; the ship has two entries, Run and Phase.Run, and both resolve in resumeFirst", entries)
	}
}
