package gc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"

	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
)

var ErrProcessSenderMissing = errors.New("gc: processes check has no injected signal sender")

const (
	processCheckName        = "processes"
	processRulePrefix       = "process."
	ruleFinishedCycleOrphan = processRulePrefix + "finished_cycle_orphan"
	processActionTerminate  = "terminate"
)

type ProcessSource struct {
	Reaper   proctree.Reaper
	Dispatch DispatchProcessOptions
}

type processCheck struct{}

func (processCheck) Name() string { return processCheckName }

func (processCheck) Scope() CheckScope { return ScopeCycle }

func (processCheck) Scan(ctx context.Context, cc CheckContext) ([]CheckItem, error) {
	orphans, err := scanFinishedCycleOrphans(ctx, cc)
	if err != nil {
		return nil, err
	}
	dispatch, err := scanDispatchProcesses(ctx, cc.Processes)
	if err != nil {
		return nil, err
	}
	return append(orphans, dispatch...), nil
}

func (processCheck) Apply(ctx context.Context, cc CheckContext) error {
	src := cc.Processes
	if src.Reaper.Signal == nil {
		return ErrProcessSenderMissing
	}
	var errs []error
	kill := func(pid int) error {
		err := src.Reaper.Signal(pid, syscall.SIGTERM)
		if err != nil {
			errs = append(errs, fmt.Errorf("signal pid %d: %w", pid, err))
		}
		return err
	}
	orphanRep := ReapFinishedCycleOrphans(ctx, worktreeCheck{}.options(cc), kill)
	for _, msg := range orphanRep.Errors {
		if !strings.HasPrefix(msg, "signal pid ") {
			errs = append(errs, errors.New(msg))
		}
	}
	if src.Reaper.List != nil {
		rep := src.Reaper.Reap(ctx, proctree.AnyOf(StaleDispatch(src.Dispatch), OrphanLogTail(src.Dispatch)))
		for _, msg := range rep.Errors {
			errs = append(errs, errors.New(msg))
		}
		for _, p := range rep.Survivors {
			errs = append(errs, fmt.Errorf("pid %d (%s) is alive after SIGKILL", p.Pid, p.Comm))
		}
	}
	return errors.Join(errs...)
}

func scanFinishedCycleOrphans(ctx context.Context, cc CheckContext) ([]CheckItem, error) {
	opts := worktreeCheck{}.options(cc)
	procs, err := opts.listProcesses(ctx)
	if err != nil {
		return nil, err
	}
	var items []CheckItem
	for _, p := range opts.FinishedCycleOrphans(procs) {
		items = append(items, CheckItem{
			Subject:  fmt.Sprintf("pid %d", p.Pid),
			Action:   processActionTerminate,
			Rule:     ruleFinishedCycleOrphan,
			Evidence: fmt.Sprintf("cwd=%s ppid=%d", p.Cwd, p.Ppid),
		})
	}
	return items, nil
}

func scanDispatchProcesses(ctx context.Context, src ProcessSource) ([]CheckItem, error) {
	if src.Reaper.List == nil {
		return nil, nil
	}
	table, err := src.Reaper.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("gc: list processes: %w", err)
	}
	var items []CheckItem
	for _, it := range PlanDispatchProcesses(table, src.Dispatch) {
		items = append(items, CheckItem{
			Subject:  fmt.Sprintf("pid %d", it.Process.Pid),
			Action:   processActionTerminate,
			Rule:     processRulePrefix + it.Rule,
			Evidence: dispatchEvidence(it),
		})
	}
	return items, nil
}

func dispatchEvidence(it DispatchProcessItem) string {
	p := it.Process
	if it.Rule == RuleStaleDispatch {
		return fmt.Sprintf("comm=%s dispatch=%s", p.Comm, p.Env[ipcenv.DispatchIDKey])
	}
	return fmt.Sprintf("comm=%s args=%q", p.Comm, p.Args)
}
