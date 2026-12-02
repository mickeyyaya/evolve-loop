// Package inputs loads the graph, the changed paths and the rows that testselect.Select reads.
// See docs/architecture/packages/internal-testselect-inputs.md.
package inputs

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/changedpkgs"
	"github.com/mickeyyaya/evolve-loop/go/internal/repocontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/testselect"
)

const (
	listTimeout = 30 * time.Second
	listFields  = "-json=ImportPath,ForTest,Deps,EmbedPatterns,TestEmbedPatterns,XTestEmbedPatterns"
	moduleDir   = "go"
)

type thisPackage struct{}

func modulePath() string {
	module, _, _ := strings.Cut(reflect.TypeOf(thisPackage{}).PkgPath(), "/internal/")
	return module
}

type Loader struct {
	Run     sysexec.RunFunc
	Timeout time.Duration
	Module  string
}

func NewLoader() Loader {
	return Loader{Run: sysexec.DefaultRunner, Timeout: listTimeout, Module: modulePath()}
}

type Fault struct {
	Cause string
	Err   error
}

func (f *Fault) Error() string {
	return fmt.Sprintf("test selection %s: %v", f.Cause, f.Err)
}

func (l Loader) Graph(ctx context.Context, dir, tags string) (testselect.Graph, error) {
	ctx, cancel := context.WithTimeout(ctx, l.Timeout)
	defer cancel()
	args := []string{"list", "-e", "-test", "-race"}
	if tags != "" {
		args = append(args, "-tags", tags)
	}
	args = append(args, listFields, "./...")
	out, err := sysexec.Output(ctx, l.Run, dir, "go", args...)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return testselect.Graph{}, fmt.Errorf("go list passed its limit of %s: %w", l.Timeout, ctxErr)
	}
	if err != nil {
		return testselect.Graph{}, err
	}
	return testselect.ParseGraph(strings.NewReader(out), l.Module)
}

func (l Loader) Input(ctx context.Context, root, base, tags string) (testselect.Input, *Fault) {
	if base == "" {
		return testselect.Input{}, &Fault{Cause: testselect.CauseBase, Err: fmt.Errorf("no base to diff against")}
	}
	files, ok := changedpkgs.ChangedFilesChecked(root, base)
	if !ok {
		return testselect.Input{}, &Fault{Cause: testselect.CauseDiff, Err: fmt.Errorf("the change against %s cannot be read", base)}
	}
	graph, err := l.Graph(ctx, filepath.Join(root, moduleDir), tags)
	if err != nil {
		return testselect.Input{}, &Fault{Cause: testselect.CauseGraph, Err: err}
	}
	return testselect.Input{Changed: changes(files), Graph: graph, Rows: Rows(), Pack: Pack()}, nil
}

func changes(files []changedpkgs.ChangedFile) []testselect.Change {
	out := make([]testselect.Change, 0, len(files))
	for _, f := range files {
		out = append(out, testselect.Change{Path: f.Path, OldPath: f.OldPath})
	}
	return out
}

func Rows() []testselect.Row {
	var rows []testselect.Row
	for _, read := range repocontract.DataFileReads() {
		rows = append(rows, testselect.Row{Package: read.Package, Path: read.Path, Tests: read.Tests})
	}
	for _, sel := range repocontract.TreeReadingTests() {
		rows = append(rows, testselect.Row{Package: sel.Package, Path: repocontract.WholeRepository, Tests: slices.Clone(sel.Tests)})
	}
	return rows
}

func Pack() []string { return repocontract.Packages() }
