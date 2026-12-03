package gc

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type CheckItem struct {
	Subject  string `json:"subject"`
	Action   string `json:"action"`
	Rule     string `json:"rule"`
	Evidence string `json:"evidence"`
}

type CheckResult struct {
	Name  string      `json:"name"`
	Items []CheckItem `json:"items"`
}

type CheckReport struct {
	Checks []CheckResult `json:"checks"`
}

type CheckScope string

const (
	ScopeCycle CheckScope = "cycle"
	ScopeHost  CheckScope = "host"
)

var ErrCycleIDRequired = errors.New("gc: a cycle-scoped run needs a cycle id")

type CheckContext struct {
	CycleID     string
	ProjectRoot string
	EvolveDir   string
	Policy      Policy
	Worktrees   WorktreeOptions
	Processes   ProcessSource
	GoCache     GoCacheSource
}

type Check interface {
	Name() string
	Scope() CheckScope
	Scan(ctx context.Context, cc CheckContext) ([]CheckItem, error)
	Apply(ctx context.Context, cc CheckContext) error
}

func DefaultChecks() []Check {
	return []Check{worktreeCheck{}, tempCheck{}, branchCheck{}, runDirCheck{}, processCheck{}, gocacheCheck{}}
}

func SelectChecks(only string) ([]Check, error) {
	all := DefaultChecks()
	if only == "" {
		return all, nil
	}
	names := make([]string, 0, len(all))
	for _, chk := range all {
		names = append(names, chk.Name())
		if chk.Name() == only {
			return []Check{chk}, nil
		}
	}
	return nil, fmt.Errorf("unknown --only check %q (valid: %s)", only, strings.Join(names, ", "))
}

func RunChecks(ctx context.Context, cc CheckContext, checks []Check) (CheckReport, error) {
	results := make([]CheckResult, 0, len(checks))
	for _, chk := range checks {
		items, err := chk.Scan(ctx, cc)
		if err != nil {
			return CheckReport{}, err
		}
		if items == nil {
			items = []CheckItem{}
		}
		results = append(results, CheckResult{
			Name:  chk.Name(),
			Items: items,
		})
	}
	return CheckReport{Checks: results}, nil
}

func CycleChecks() []Check {
	var out []Check
	for _, chk := range DefaultChecks() {
		if chk.Scope() == ScopeCycle {
			out = append(out, chk)
		}
	}
	return out
}

func RunCycleChecks(ctx context.Context, cc CheckContext, cycleID string) (CheckReport, error) {
	if cycleID == "" {
		return CheckReport{}, ErrCycleIDRequired
	}
	cc.CycleID = cycleID
	return RunChecks(ctx, cc, CycleChecks())
}

func ApplyCycleChecks(ctx context.Context, cc CheckContext, cycleID string) error {
	if cycleID == "" {
		return ErrCycleIDRequired
	}
	cc.CycleID = cycleID
	for _, chk := range CycleChecks() {
		if err := chk.Apply(ctx, cc); err != nil {
			return fmt.Errorf("gc: cycle check %s: %w", chk.Name(), err)
		}
	}
	return nil
}
