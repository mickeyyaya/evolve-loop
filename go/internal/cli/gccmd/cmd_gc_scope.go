package gccmd

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/looppreflight"
)

const (
	gcScopeCache   = "cache"
	gcScopeSalvage = "salvage"
)

var gcDiskFreeBytes = looppreflight.DiskFreeBytes

func SetDiskFreeBytes(fn func(string) (uint64, error)) func() {
	prev := gcDiskFreeBytes
	gcDiskFreeBytes = fn
	return func() { gcDiskFreeBytes = prev }
}

var gcGoCacheDir = GoCacheDir

func SetGoCacheDir(fn func(context.Context) (string, error)) func() {
	prev := gcGoCacheDir
	gcGoCacheDir = fn
	return func() { gcGoCacheDir = prev }
}

var gcScopes = map[string]func(gcRun, string) int{
	gcScopeCache:   gcRun.cacheScope,
	gcScopeSalvage: gcRun.salvageScope,
}

func gcScopeNames() string {
	return strings.Join(slices.Sorted(maps.Keys(gcScopes)), ", ")
}

func (r gcRun) cacheScope(projectRoot string) int {
	projectRoot, pol, ok := r.loadPolicy(projectRoot)
	if !ok {
		return 1
	}
	r.projectRoot = projectRoot
	r.diskSignals(projectRoot, pol)
	gcPol := Block(pol)
	if r.diskFreeAboveTrim(projectRoot, gcPol) {
		return 0
	}
	failed := r.step(func(s gcRun) bool { return s.goCache(gcPol) })
	if r.stopped() {
		fmt.Fprintf(r.stderr, "evolve gc: stopped between the cache steps: the temp sweep did not run\n")
		return 1
	}
	failed = r.step(func(s gcRun) bool { return s.pipelineTemp(gcPol.PipelineTempHours()) }) || failed
	if failed {
		return 1
	}
	return 0
}

func (r gcRun) stopped() bool { return r.cancellable && r.ctx.Err() != nil }

func (r gcRun) diskFreeAboveTrim(projectRoot string, pol gc.Policy) bool {
	floor := pol.CacheTrimFreeBytes()
	if floor == 0 {
		return false
	}
	free, err := gcDiskFreeBytes(projectRoot)
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: WARN: disk free unreadable (%v); trimming the cache anyway\n", err)
		return false
	}
	if free < floor {
		return false
	}
	fmt.Fprintf(r.stdout, "evolve gc: go build cache trim skipped: disk free %s is at or above gc.cache_trim_free_gb (%s)\n", gcSize(int64(free)), gcSize(int64(floor)))
	return true
}

func (r gcRun) salvageScope(projectRoot string) int {
	projectRoot, pol, ok := r.loadPolicy(projectRoot)
	if !ok {
		return 1
	}
	r.projectRoot = projectRoot
	gcPol := Block(pol)
	opts := r.deps.worktreeGCOptions(projectRoot, filepath.Join(projectRoot, ".evolve"), gcPol.Worktrees, r.stdout)
	opts.Exec = r.exec
	items, err := gc.PlanSalvageRepack(opts)
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: salvage plan failed: %v\n", err)
		return 1
	}
	r.salvageReport(items)
	maxBytes := gcPol.SalvageMaxBytes()
	if r.dryRun {
		return r.salvageDryRetention(opts, maxBytes)
	}
	freed, err := gc.ApplySalvageRepack(opts, items)
	fmt.Fprintf(r.stdout, "evolve gc: salvage freed %s\n", gcSize(freed))
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: salvage apply failed: %v\n", err)
		return 1
	}
	return r.salvageApplyRetention(opts, maxBytes)
}

func (r gcRun) salvageDryRetention(opts gc.WorktreeOptions, maxBytes int64) int {
	retPlan, err := gc.PlanSalvageRetention(opts, maxBytes)
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: salvage retention plan failed: %v\n", err)
		return 1
	}
	r.salvageRetentionReport(retPlan)
	return 0
}

func (r gcRun) salvageApplyRetention(opts gc.WorktreeOptions, maxBytes int64) int {
	if maxBytes <= 0 {
		return 0
	}
	retPlan, err := gc.PlanSalvageRetention(opts, maxBytes)
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: salvage retention plan failed: %v\n", err)
		return 1
	}
	r.salvageRetentionReport(retPlan)
	evicted, err := gc.ApplySalvageRetention(opts, retPlan)
	fmt.Fprintf(r.stdout, "evolve gc: salvage retention evicted %s\n", gcSize(evicted))
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: salvage retention apply failed: %v\n", err)
		return 1
	}
	return 0
}

func (r gcRun) salvageRetentionReport(plan gc.SalvageRetentionPlan) {
	if plan.CapBytes <= 0 {
		return
	}
	var evictCount int
	var evictBytes int64
	for _, it := range plan.Items {
		if it.Action == gc.SalvageEvict {
			evictCount++
			evictBytes += it.Bytes
		}
		fmt.Fprintf(r.stdout, "  %s %s %s (%s)\n", strings.ToUpper(string(it.Action)), it.Leaf, gcSize(it.Bytes), it.Reason)
	}
	r.summary("salvage store %s vs cap %s: %d leaf/leaves would be evicted (%s)", "salvage store %s vs cap %s: %d leaf/leaves to evict (%s)", gcSize(plan.TotalBytes), gcSize(plan.CapBytes), evictCount, gcSize(evictBytes))
	if plan.RemainingBytes > plan.CapBytes {
		fmt.Fprintf(r.stderr, "evolve gc: WARN: salvage store still holds %s over its %s cap\n", gcSize(plan.RemainingBytes), gcSize(plan.CapBytes))
	}
}

func (r gcRun) salvageReport(items []gc.SalvageRepackItem) {
	var reclaimable int64
	for _, it := range items {
		fmt.Fprintf(r.stdout, "  %s %s %s (%s)\n", strings.ToUpper(string(it.Action)), it.Leaf, gcSize(it.Bytes), it.Reason)
		if it.Action != gc.SalvageKeep {
			reclaimable += it.Bytes
		}
	}
	r.summary("%d salvage bundle(s) listed, at most %s reclaimable", "%d salvage bundle(s) listed, at most %s reclaimable", len(items), gcSize(reclaimable))
}
