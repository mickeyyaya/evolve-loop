package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/codequality"
	"github.com/mickeyyaya/evolve-loop/go/internal/testaudit"
)

const (
	testAuditFloorPrefix = "test-audit ratchet: "
	testAuditPkg         = "./internal/testaudit"
)

func testAuditFailures(ctx context.Context, in ReviewInput) []string {
	if in.Worktree == "" {
		return nil
	}
	paths, err := worktreePathsSince(ctx, in.Worktree, floorBase(in), "--no-renames")
	if err != nil {
		return []string{fmt.Sprintf("%sthe changed paths cannot be read (%v) — the audit cannot tell which packages changed; fix the git state and run the floor again", testAuditFloorPrefix, err)}
	}
	return auditChangedPaths(ctx, in.Worktree, paths, nil)
}

func TddTestAuditFailures(ctx context.Context, worktree, base string, cycle int) []string {
	if worktree == "" {
		return nil
	}
	var predicateDir []string
	if cycle > 0 {
		predicateDir = []string{fmt.Sprintf("acs/cycle%d", cycle)}
	}
	paths, err := worktreePathsSince(ctx, worktree, base, "--no-renames")
	if err != nil {
		scope := "none"
		if len(predicateDir) > 0 {
			scope = strings.Join(predicateDir, ", ")
		}
		fmt.Fprintf(os.Stderr, "[tdd-floor] WARN test-audit scope narrowed to %s (%s)\n", scope, strings.ReplaceAll(err.Error(), "\n", "; "))
	}
	return auditChangedPaths(ctx, worktree, paths, predicateDir)
}

func auditChangedPaths(ctx context.Context, worktree string, paths, also []string) []string {
	scope := testaudit.AuditScope(paths)
	moduleDir := codequality.ModuleDir(worktree)
	if scope.Whole {
		return wholeTestAuditFailures(ctx, moduleDir)
	}
	return packageAuditFailures(moduleDir, append(scope.Packages, also...))
}

func packageAuditFailures(moduleDir string, pkgs []string) []string {
	if len(pkgs) == 0 {
		return nil
	}
	cfg, err := testaudit.LoadConfig(moduleDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return []string{fmt.Sprintf("%sthe audit config of the worktree cannot be loaded: %v", testAuditFloorPrefix, err)}
	}
	var out []string
	for _, problem := range testaudit.Problems(testaudit.CheckPackages(moduleDir, pkgs, cfg)) {
		out = append(out, testAuditLine(problem))
	}
	return out
}

func wholeTestAuditFailures(ctx context.Context, moduleDir string) []string {
	output, passed := buildSelfCheckRunner(ctx, moduleDir, testAuditPkg)
	if passed {
		return nil
	}
	return []string{fmt.Sprintf("%sthe audit rules, config or central baselines changed, so %s ran in the worktree and is RED:\n%s", testAuditFloorPrefix, testAuditPkg, floorFailureDiagnostic(output))}
}

func testAuditLine(problem error) string {
	var row *testaudit.RowError
	if !errors.As(problem, &row) {
		return testAuditFloorPrefix + problem.Error()
	}
	if errors.Is(problem, testaudit.ErrStaleBaselineRow) {
		return fmt.Sprintf("%s%v — delete the stale row of %s from the central baseline file", testAuditFloorPrefix, problem, row.Finding.Package)
	}
	return fmt.Sprintf("%s%v — remove the weak pattern (for error text: a sentinel error and errors.Is); Rebaseline refuses new rows", testAuditFloorPrefix, problem)
}

func testAuditLinePackage(line string) (string, bool) {
	body, ok := strings.CutPrefix(line, testAuditFloorPrefix)
	if !ok {
		return "", false
	}
	return testaudit.MissingRowPackage(body)
}
