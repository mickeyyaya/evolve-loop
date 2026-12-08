// Package gcpolicy is the zero-dependency leaf holding the
// `.evolve/policy.json` `gc` block — the retention engine's CONFIG
// vocabulary, split from the engine itself (internal/gc).
package gcpolicy

import (
	"slices"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/diskfloor"
)

type Policy struct {
	Mode                 string     `json:"mode,omitempty"`
	Runs                 RunsPolicy `json:"runs,omitempty"`
	SalvageTTLDays       int        `json:"salvage_ttl_days,omitempty"`
	SalvageMaxMB         int        `json:"salvage_max_mb,omitempty"`
	LogsTTLDays          int        `json:"logs_ttl_days,omitempty"`
	TrackerTTLDays       int        `json:"tracker_ttl_days,omitempty"`
	GoCacheTTLHours      int        `json:"go_cache_ttl_hours,omitempty"`
	GoCacheMaxGB         int        `json:"go_cache_max_gb,omitempty"`
	GoCacheKeepMinutes   int        `json:"go_cache_keep_minutes,omitempty"`
	CacheTrimFreeGB      int        `json:"cache_trim_free_gb,omitempty"`
	TempTTLHours         int        `json:"temp_ttl_hours,omitempty"`
	PipelineTempTTLHours int        `json:"pipeline_temp_ttl_hours,omitempty"`

	DiskFloorGB     int    `json:"disk_floor_gb,omitempty"`
	DiskWarnGB      int    `json:"disk_warn_gb,omitempty"`
	SeatSessionRoot string `json:"seat_session_root,omitempty"`

	TestCacheTTLDays int `json:"testcache_ttl_days,omitempty"`
	TestCacheMaxMB   int `json:"testcache_max_mb,omitempty"`

	GuardsLogMaxMB          int    `json:"guards_log_max_mb,omitempty"`
	VerdictCacheKeepEntries int    `json:"verdict_cache_keep,omitempty"`
	LedgerSealKeepLines     int    `json:"ledger_seal_keep,omitempty"`
	LedgerSeal              string `json:"ledger_seal,omitempty"`

	Logs         LogsPolicy         `json:"logs,omitempty"`
	Worktrees    WorktreesPolicy    `json:"worktrees,omitempty"`
	DevWorktrees DevWorktreesPolicy `json:"dev_worktrees,omitempty"`
	RemoteSweep  RemoteSweepPolicy  `json:"remote_sweep,omitempty"`
	Branches     BranchesPolicy     `json:"branches,omitempty"`
	Sentinel     SentinelPolicy     `json:"sentinel,omitempty"`
	Review       ReviewPolicy       `json:"review,omitempty"`
}

type RunsPolicy struct {
	KeepFull             int `json:"keep_full,omitempty"`
	ArchiveAfterDays     int `json:"archive_after_days,omitempty"`
	DeleteAfterDays      int `json:"delete_after_days,omitempty"`
	ArchiveRetentionDays int `json:"archive_retention_days,omitempty"`
}

const defaultArchiveRetentionDays = 90

func (r RunsPolicy) ArchiveRetention() time.Duration {
	days := r.ArchiveRetentionDays
	if days <= 0 {
		days = defaultArchiveRetentionDays
	}
	return time.Duration(days) * 24 * time.Hour
}

type WorktreesPolicy struct {
	KeepRecent        int `json:"keep_recent,omitempty"`
	MinAgeMinutes     int `json:"min_age_minutes,omitempty"`
	SalvageAfterHours int `json:"salvage_after_hours,omitempty"`
	DevQuietMinutes   int `json:"dev_quiet_minutes,omitempty"`
}

func (p Policy) WithDefaults() Policy {
	if p.Runs.KeepFull == 0 {
		p.Runs.KeepFull = 10
	}
	if p.SalvageTTLDays == 0 {
		p.SalvageTTLDays = 30
	}
	if p.LogsTTLDays == 0 {
		p.LogsTTLDays = 30
	}
	if p.TrackerTTLDays == 0 {
		p.TrackerTTLDays = 7
	}
	return p
}

const (
	defaultGoCacheMaxGB = 20
	defaultGoCacheKeep  = 2 * time.Hour

	defaultPipelineTempTTLHours = 2
	bytesPerGB                  = int64(1e9)
)

func (p Policy) GoCacheMaxBytes() int64 {
	if p.GoCacheMaxGB <= 0 {
		return defaultGoCacheMaxGB * bytesPerGB
	}
	return int64(p.GoCacheMaxGB) * bytesPerGB
}

func (p Policy) PipelineTempHours() int {
	if p.PipelineTempTTLHours <= 0 {
		return defaultPipelineTempTTLHours
	}
	return p.PipelineTempTTLHours
}

func (p Policy) GoCacheKeep() time.Duration {
	if p.GoCacheKeepMinutes <= 0 {
		return defaultGoCacheKeep
	}
	return time.Duration(p.GoCacheKeepMinutes) * time.Minute
}

func (p Policy) CacheTrimFreeBytes() uint64 {
	if p.CacheTrimFreeGB <= 0 {
		return 0
	}
	return uint64(p.CacheTrimFreeGB) * uint64(bytesPerGB)
}

func (p Policy) SalvageMaxBytes() int64 {
	if p.SalvageMaxMB <= 0 {
		return 0
	}
	return int64(p.SalvageMaxMB) * bytesPerMB
}

func (p Policy) DiskFloorBytes() uint64 {
	res, _ := diskfloor.Resolve(nil, p, nil, diskfloor.DefaultGCFloorBytes, nil)
	return res.FloorBytes
}

func (p Policy) DiskWarnBytes() uint64 {
	res, _ := diskfloor.Resolve(nil, p, nil, diskfloor.DefaultGCFloorBytes, nil)
	return res.WarnBytes
}

const (
	defaultTestCacheTTLDays = 14
	defaultTestCacheMaxMB   = 256
)

func (p Policy) TestCacheTTL() time.Duration {
	if p.TestCacheTTLDays <= 0 {
		return defaultTestCacheTTLDays * 24 * time.Hour
	}
	return time.Duration(p.TestCacheTTLDays) * 24 * time.Hour
}

func (p Policy) TestCacheMaxBytes() int64 {
	if p.TestCacheMaxMB <= 0 {
		return defaultTestCacheMaxMB * bytesPerMB
	}
	return int64(p.TestCacheMaxMB) * bytesPerMB
}

const (
	defaultDevQuietMinutes = 120
	minDevQuietMinutes     = 30
)

func (w WorktreesPolicy) DevQuietPeriod() time.Duration {
	switch {
	case w.DevQuietMinutes <= 0:
		return defaultDevQuietMinutes * time.Minute
	case w.DevQuietMinutes < minDevQuietMinutes:
		return minDevQuietMinutes * time.Minute
	}
	return time.Duration(w.DevQuietMinutes) * time.Minute
}

const (
	defaultDevArchiveAfterDays = 14
	defaultDevSweepBudgetSecs  = 300
)

type DevWorktreesPolicy struct {
	ArchiveAfterDays   int      `json:"archive_after_days,omitempty"`
	SweepBudgetSeconds int      `json:"sweep_budget_seconds,omitempty"`
	Protected          []string `json:"protected,omitempty"`
}

func (d DevWorktreesPolicy) SweepBudget() time.Duration {
	secs := d.SweepBudgetSeconds
	if secs <= 0 {
		secs = defaultDevSweepBudgetSecs
	}
	return time.Duration(secs) * time.Second
}

func (d DevWorktreesPolicy) ArchiveAfter() time.Duration {
	days := d.ArchiveAfterDays
	if days <= 0 {
		days = defaultDevArchiveAfterDays
	}
	return time.Duration(days) * 24 * time.Hour
}

const (
	remoteStageShadow  = "shadow"
	remoteStageEnforce = "enforce"
)

type RemoteSweepPolicy struct {
	Stage string `json:"stage,omitempty"`
}

func (p Policy) RemoteStage() string {
	if p.RemoteSweep.Stage == remoteStageEnforce {
		return remoteStageEnforce
	}
	return remoteStageShadow
}

var defaultOwnedBranchPrefixes = []string{
	"console/",
	"policy/",
	"docs/",
	"inbox/",
	"integration/",
	"fix/",
	"chore/",
}

const defaultClosedGraceDays = 3

type BranchesPolicy struct {
	OwnedPrefixes   []string `json:"owned_prefixes,omitempty"`
	ClosedGraceDays int      `json:"closed_grace_days,omitempty"`
}

func (b BranchesPolicy) OwnedPrefixList() []string {
	if len(b.OwnedPrefixes) > 0 {
		return slices.Clone(b.OwnedPrefixes)
	}
	return slices.Clone(defaultOwnedBranchPrefixes)
}

func (b BranchesPolicy) ClosedGrace() time.Duration {
	days := b.ClosedGraceDays
	if days <= 0 {
		days = defaultClosedGraceDays
	}
	return time.Duration(days) * 24 * time.Hour
}

func (b BranchesPolicy) IsOwned(branch string) bool {
	if strings.HasPrefix(branch, "cycle-") {
		return false
	}
	for _, prefix := range b.OwnedPrefixList() {
		if strings.HasPrefix(branch, prefix) {
			return true
		}
	}
	return false
}

const defaultCacheCounterTolerancePct = 10.0

type ReviewPolicy struct {
	CacheCounterTolerancePct float64                      `json:"cache_counter_tolerance_pct,omitempty"`
	Checks                   map[string]ReviewCheckPolicy `json:"checks,omitempty"`
}

type ReviewCheckPolicy struct {
	Action       string  `json:"action,omitempty"`
	Retry        *bool   `json:"retry,omitempty"`
	TolerancePct float64 `json:"tolerance_pct,omitempty"`
}

func (r ReviewPolicy) CounterTolerancePct() float64 {
	if r.CacheCounterTolerancePct > 0 {
		return r.CacheCounterTolerancePct
	}
	if c, ok := r.Checks["gocache"]; ok && c.TolerancePct > 0 {
		return c.TolerancePct
	}
	if c, ok := r.Checks["cache"]; ok && c.TolerancePct > 0 {
		return c.TolerancePct
	}
	return defaultCacheCounterTolerancePct
}

func (c ReviewCheckPolicy) RetryAllowed(defaultRetry bool) bool {
	if c.Retry != nil {
		return *c.Retry
	}
	return defaultRetry
}
