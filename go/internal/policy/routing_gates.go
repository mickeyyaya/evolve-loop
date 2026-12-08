package policy

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
)

const defaultObservationMaskWindow = 10

type ObservationMaskPolicy struct {
	WindowTurns int `json:"window_turns,omitempty"`
}

func (p Policy) ObservationMaskConfig() ObservationMaskPolicy {
	c := ObservationMaskPolicy{WindowTurns: defaultObservationMaskWindow}
	if p.ObservationMask != nil && p.ObservationMask.WindowTurns > 0 {
		c.WindowTurns = p.ObservationMask.WindowTurns
	}
	return c
}

type RouterPolicy struct {
	RouterReplan string `json:"router_replan,omitempty"`
	RoutingJudge bool   `json:"routing_judge,omitempty"`
	ReconDigest  bool   `json:"recon_digest,omitempty"`
	ReplanDepth  int    `json:"replan_depth,omitempty"`
	PlanModel    string `json:"plan_model,omitempty"`
	ProposeModel string `json:"propose_model,omitempty"`
	CLI          string `json:"cli,omitempty"`
	Model        string `json:"model,omitempty"`

	DynamicRouting        string            `json:"dynamic_routing,omitempty"`
	RoutingMode           string            `json:"routing_mode,omitempty"`
	ConditionalMandatory  map[string]string `json:"conditional_mandatory,omitempty"`
	MaxOptionalInsertions *int              `json:"max_optional_insertions,omitempty"`
}

func (p Policy) RouterConfig() RouterPolicy {
	c := RouterPolicy{RouterReplan: "shadow", ReplanDepth: 1}
	if p.Router == nil {
		return c
	}
	if p.Router.RouterReplan != "" {
		c.RouterReplan = p.Router.RouterReplan
	}
	c.RoutingJudge = p.Router.RoutingJudge
	c.ReconDigest = p.Router.ReconDigest
	if p.Router.ReplanDepth > 0 {
		c.ReplanDepth = p.Router.ReplanDepth
	}
	c.PlanModel = p.Router.PlanModel
	c.ProposeModel = p.Router.ProposeModel
	c.CLI = p.Router.CLI
	c.Model = p.Router.Model
	c.DynamicRouting = p.Router.DynamicRouting
	c.RoutingMode = p.Router.RoutingMode
	c.ConditionalMandatory = maps.Clone(p.Router.ConditionalMandatory)
	c.MaxOptionalInsertions = p.Router.MaxOptionalInsertions
	return c
}

type GatesPolicy struct {
	ContractGate   string `json:"contract_gate,omitempty"`
	EvalGate       string `json:"eval_gate,omitempty"`
	TriageCapGate  string `json:"triage_cap_gate,omitempty"`
	ReviewGate     string `json:"review_gate,omitempty"`
	TopNGate       string `json:"topn_gate,omitempty"`
	ReportSizeGate string `json:"report_size_gate,omitempty"`
	ManifestGate   string `json:"manifest_gate,omitempty"`

	RepoContractGate string `json:"repo_contract_gate,omitempty"`

	IdenticalRebase *IdenticalRebasePolicy `json:"identical_rebase,omitempty"`

	FloorGuardTier *FloorGuardTierPolicy `json:"floor_guard_tier,omitempty"`

	ScanCacheGate          string `json:"scan_cache_gate,omitempty"`
	ScanCacheMaxMB         int    `json:"scan_cache_max_mb,omitempty"`
	ScanCacheBudgetSeconds int    `json:"scan_cache_budget_seconds,omitempty"`

	BaseRedRerunSeconds int `json:"base_red_rerun_seconds,omitempty"`

	FloorRetakeBudget *int `json:"floor_retake_budget,omitempty"`

	FloorRetakeLoadPerCore float64 `json:"floor_retake_load_per_core,omitempty"`

	MainRedStop string `json:"main_red_stop,omitempty"`

	MainRedStopBoundMinutes int `json:"main_red_stop_bound_minutes,omitempty"`

	MainCIPollMinutes int `json:"main_ci_poll_minutes,omitempty"`

	PhaseIO string `json:"phase_io,omitempty"`

	CPUTokenPool *int `json:"cpu_token_pool,omitempty"`

	CPUTokenConsole *int `json:"cpu_token_console,omitempty"`

	ToolchainPin bool `json:"toolchain_pin,omitempty"`
}

var ErrCPUTokenBelowOne = errors.New("a CPU token value is below 1")

func (g *GatesPolicy) validate() error {
	if g == nil {
		return nil
	}
	for key, value := range map[string]*int{"cpu_token_pool": g.CPUTokenPool, "cpu_token_console": g.CPUTokenConsole} {
		if value != nil && *value < 1 {
			return fmt.Errorf("gates.%s: %d: %w", key, *value, ErrCPUTokenBelowOne)
		}
	}
	return nil
}

type IdenticalRebasePolicy struct {
	Stage config.GateStageSetting `json:"stage,omitempty"`
}

type FloorGuardTierPolicy struct {
	Stage config.GateStageSetting `json:"stage,omitempty"`
}

type GatesConfig struct {
	IdenticalRebaseStage string
	FloorGuardTierStage  string

	CPUTokenPool    int
	CPUTokenConsole int

	ContractGate     string
	EvalGate         string
	TriageCapGate    string
	ReviewGate       string
	ReportSizeGate   string
	TopNGate         string
	ManifestGate     string
	RepoContractGate string
	ScanCacheGate    string

	ScanCacheMaxMB         int
	ScanCacheBudgetSeconds int

	BaseRedRerun time.Duration

	FloorRetakeBudget int

	FloorRetakeLoadPerCore float64

	MainRedStop string

	MainRedStopBound time.Duration

	MainCIPoll time.Duration

	PhaseIO string

	ToolchainPin bool
}

func defaultGatesConfig() GatesConfig {
	return GatesConfig{
		IdenticalRebaseStage:   "shadow",
		FloorGuardTierStage:    "shadow",
		ContractGate:           "enforce",
		EvalGate:               "enforce",
		TriageCapGate:          "enforce",
		ReviewGate:             "off",
		ReportSizeGate:         "shadow",
		TopNGate:               "enforce",
		ManifestGate:           "shadow",
		RepoContractGate:       "enforce",
		ScanCacheGate:          "shadow",
		ScanCacheMaxMB:         defaultScanCacheMaxMB,
		ScanCacheBudgetSeconds: defaultScanCacheBudgetSeconds,
		BaseRedRerun:           defaultBaseRedRerunSeconds * time.Second,
		FloorRetakeBudget:      defaultFloorRetakeBudget,
		FloorRetakeLoadPerCore: defaultFloorRetakeLoadPerCore,
		MainRedStop:            "shadow",
		MainRedStopBound:       defaultMainRedStopBoundMinutes * time.Minute,
		MainCIPoll:             defaultMainCIPollMinutes * time.Minute,
	}
}

func (p Policy) GatesConfig() GatesConfig {
	c := defaultGatesConfig()
	if p.Gates == nil {
		return c
	}
	if p.Gates.ContractGate != "" {
		c.ContractGate = p.Gates.ContractGate
	}
	if p.Gates.EvalGate != "" {
		c.EvalGate = p.Gates.EvalGate
	}
	if p.Gates.TriageCapGate != "" {
		c.TriageCapGate = p.Gates.TriageCapGate
	}
	if p.Gates.ReviewGate != "" {
		c.ReviewGate = p.Gates.ReviewGate
	}
	if p.Gates.ReportSizeGate != "" {
		c.ReportSizeGate = p.Gates.ReportSizeGate
	}
	if p.Gates.TopNGate != "" {
		c.TopNGate = p.Gates.TopNGate
	}
	if p.Gates.ManifestGate != "" {
		c.ManifestGate = p.Gates.ManifestGate
	}
	if p.Gates.RepoContractGate != "" {
		c.RepoContractGate = p.Gates.RepoContractGate
	}
	if p.Gates.IdenticalRebase != nil && p.Gates.IdenticalRebase.Stage != "" {
		c.IdenticalRebaseStage = string(p.Gates.IdenticalRebase.Stage)
	}
	if p.Gates.FloorGuardTier != nil && p.Gates.FloorGuardTier.Stage != "" {
		c.FloorGuardTierStage = string(p.Gates.FloorGuardTier.Stage)
	}
	c.applyScanCache(p.Gates)
	c.applyBaseRedRerun(p.Gates)
	c.applyFloorRetake(p.Gates)
	c.applyMainRedStop(p.Gates)
	c.PhaseIO = p.Gates.PhaseIO
	c.ToolchainPin = p.Gates.ToolchainPin
	c.applyCPUTokens(p.Gates)
	return c
}

func (c *GatesConfig) applyScanCache(g *GatesPolicy) {
	if g.ScanCacheGate != "" {
		c.ScanCacheGate = g.ScanCacheGate
	}
	if g.ScanCacheMaxMB > 0 {
		c.ScanCacheMaxMB = g.ScanCacheMaxMB
	}
	if g.ScanCacheBudgetSeconds > 0 {
		c.ScanCacheBudgetSeconds = g.ScanCacheBudgetSeconds
	}
}

func (c GatesConfig) MainRedStopEnforced() bool {
	return c.MainRedStop == failClosedStage
}

func (c *GatesConfig) applyMainRedStop(g *GatesPolicy) {
	if g.MainRedStop != "" {
		c.MainRedStop = g.MainRedStop
	}
	if g.MainRedStopBoundMinutes > 0 {
		c.MainRedStopBound = time.Duration(g.MainRedStopBoundMinutes) * time.Minute
	}
	if g.MainCIPollMinutes > 0 {
		c.MainCIPoll = time.Duration(g.MainCIPollMinutes) * time.Minute
	}
}

func (c *GatesConfig) applyCPUTokens(g *GatesPolicy) {
	if g.CPUTokenPool != nil {
		c.CPUTokenPool = *g.CPUTokenPool
	}
	if g.CPUTokenConsole != nil {
		c.CPUTokenConsole = *g.CPUTokenConsole
	}
}

func (c *GatesConfig) applyBaseRedRerun(g *GatesPolicy) {
	if g.BaseRedRerunSeconds > 0 {
		c.BaseRedRerun = time.Duration(g.BaseRedRerunSeconds) * time.Second
	}
}

func (c *GatesConfig) applyFloorRetake(g *GatesPolicy) {
	if g.FloorRetakeBudget != nil {
		c.FloorRetakeBudget = max(*g.FloorRetakeBudget, 0)
	}
	if g.FloorRetakeLoadPerCore > 0 {
		c.FloorRetakeLoadPerCore = g.FloorRetakeLoadPerCore
	}
}

const (
	defaultFloorRetakeBudget       = 3
	defaultFloorRetakeLoadPerCore  = 1.5
	defaultScanCacheMaxMB          = 2048
	defaultScanCacheBudgetSeconds  = 60
	defaultBaseRedRerunSeconds     = 300
	defaultMainRedStopBoundMinutes = 120
	defaultMainCIPollMinutes       = 10
)

type ScanCacheConfig struct {
	Gate     string
	MaxBytes int64
	Budget   time.Duration
}

func ScanCacheFor(projectRoot string) ScanCacheConfig {
	pol, err := Load(filepath.Join(projectRoot, ".evolve", "policy.json"))
	if err != nil {
		pol = Policy{}
	}
	g := pol.GatesConfig()
	return ScanCacheConfig{Gate: g.ScanCacheGate, MaxBytes: int64(g.ScanCacheMaxMB) << 20, Budget: time.Duration(g.ScanCacheBudgetSeconds) * time.Second}
}
