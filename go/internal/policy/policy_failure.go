package policy

import (
	"errors"
	"fmt"
)

const (
	LevelSystem = "system"
	LevelTask   = "task"

	ActionHaltAndDiagnose   = "halt-and-diagnose"
	ActionRetryWithFix      = "retry-with-fix"
	ActionDeferOrQuarantine = "defer-or-quarantine"

	FixTypeReintent       = "reintent"
	FixTypePipelineRepair = "pipeline-repair"
)

const (
	CategoryVerdictIncoherence    = "verdict-incoherence"
	CategoryInfraSystemic         = "infra-systemic"
	CategoryTransportHang         = "transport-hang"
	CategoryNonProgress           = "non-progress"
	CategoryCodeBuildFail         = "code-build-fail"
	CategoryCodeAuditFail         = "code-audit-fail"
	CategoryIntentMalformed       = "intent-malformed"
	CategoryExplanationCorrection = "explanation-correction"
)

type FailureCategory struct {
	Level      string `json:"level"`
	Action     string `json:"action"`
	FixType    string `json:"fix_type,omitempty"`
	Signature  string `json:"signature,omitempty"`
	Floor      bool   `json:"floor,omitempty"`
	MaxRetries int    `json:"max_retries,omitempty"`
}

type FailureThresholds struct {
	RepeatCeiling                   int `json:"repeat_ceiling,omitempty"`
	VerifiedNotLandedCeiling        int `json:"verified_not_landed_ceiling,omitempty"`
	TaskRetryCeiling                int `json:"task_retry_ceiling,omitempty"`
	GuardClassHaltCeiling           int `json:"guard_class_halt_ceiling,omitempty"`
	IdenticalFingerprintHaltCeiling int `json:"identical_fingerprint_halt_ceiling,omitempty"`
	UnexplainedFailuresHaltCeiling  int `json:"unexplained_failures_halt_ceiling,omitempty"`
	ConsecutiveFailuresHaltCeiling  int `json:"consecutive_failures_halt_ceiling,omitempty"`
	LaneDeferralHaltCeiling         int `json:"lane_deferral_halt_ceiling,omitempty"`
	ZeroShipHalt                    int `json:"zero_ship_halt,omitempty"`
	NoWorkHandoffHaltCeiling        int `json:"no_work_handoff_halt_ceiling,omitempty"`
	NoWorkHandoffWindow             int `json:"no_work_handoff_window,omitempty"`
	BuildDeepEscalateAtFailures     int `json:"build_deep_escalate_at_failures,omitempty"`
	InWaveSharedFaultLanes          int `json:"in_wave_shared_fault_lanes,omitempty"`
	InWaveWindowMinutes             int `json:"in_wave_window_minutes,omitempty"`
	InWaveStallLines                int `json:"in_wave_stall_lines,omitempty"`
	InWaveNoShipMinutes             int `json:"in_wave_no_ship_minutes,omitempty"`
	InWaveCheckIntervalSeconds      int `json:"in_wave_check_interval_seconds,omitempty"`
	InWaveMinLiveLanes              int `json:"in_wave_min_live_lanes,omitempty"`
}

type InWaveBrakeStage string

const (
	InWaveBrakeShadow  InWaveBrakeStage = "shadow"
	InWaveBrakeEnforce InWaveBrakeStage = "enforce"
)

var ErrInWaveBrakeStage = errors.New("policy: failure_policy.in_wave_brake.stage must be shadow or enforce")

type InWaveBrakePolicy struct {
	Stage InWaveBrakeStage `json:"stage,omitempty"`
}

func (p Policy) InWaveBrakeStage() (InWaveBrakeStage, error) {
	if p.SystemFailurePolicy == nil || p.SystemFailurePolicy.InWaveBrake == nil || p.SystemFailurePolicy.InWaveBrake.Stage == "" {
		return InWaveBrakeShadow, nil
	}
	switch stage := p.SystemFailurePolicy.InWaveBrake.Stage; stage {
	case InWaveBrakeShadow, InWaveBrakeEnforce:
		return stage, nil
	default:
		return "", fmt.Errorf("%w, got %q", ErrInWaveBrakeStage, stage)
	}
}

func inWaveBrakeStageReader(p Policy) (string, error) {
	stage, err := p.InWaveBrakeStage()
	return string(stage), err
}

type SystemFailurePolicy struct {
	Categories         map[string]FailureCategory `json:"categories,omitempty"`
	Thresholds         FailureThresholds          `json:"thresholds,omitempty"`
	InWaveBrake        *InWaveBrakePolicy         `json:"in_wave_brake,omitempty"`
	OnTaskRetryCeiling string                     `json:"on_task_retry_ceiling,omitempty"`
	OnSystemLevel      string                     `json:"on_system_level,omitempty"`
}

func DefaultSystemFailurePolicy() SystemFailurePolicy {
	return SystemFailurePolicy{
		Categories: map[string]FailureCategory{
			CategoryVerdictIncoherence: {Level: LevelSystem, Action: ActionHaltAndDiagnose, FixType: FixTypePipelineRepair, Floor: true,
				Signature: "recorded FAIL/WARN but on-disk audit AND acs verdicts are PASS"},
			CategoryInfraSystemic: {Level: LevelSystem, Action: ActionHaltAndDiagnose, FixType: FixTypePipelineRepair, Floor: true,
				Signature: "all CLI families exhausted / systemic infrastructure teardown"},
			CategoryTransportHang: {Level: LevelSystem, Action: ActionHaltAndDiagnose, FixType: FixTypePipelineRepair,
				Signature: "exit-transport hang: session ended without a well-formed deliverable or verdict"},
			CategoryNonProgress: {Level: LevelSystem, Action: ActionHaltAndDiagnose, FixType: FixTypePipelineRepair,
				Signature: "same task/failure-class recurs >= repeat_ceiling with no landed progress, OR verified-green not landed >= verified_not_landed_ceiling"},
			CategoryCodeBuildFail:         {Level: LevelTask, Action: ActionRetryWithFix, FixType: "build-repair", MaxRetries: 2},
			CategoryCodeAuditFail:         {Level: LevelTask, Action: ActionRetryWithFix, FixType: "address-audit-findings", MaxRetries: 2},
			CategoryIntentMalformed:       {Level: LevelTask, Action: ActionDeferOrQuarantine, FixType: FixTypeReintent},
			CategoryExplanationCorrection: {Level: LevelTask, Action: ActionRetryWithFix, FixType: "explanation-correction", MaxRetries: 1},
		},
		Thresholds:         FailureThresholds{RepeatCeiling: 2, VerifiedNotLandedCeiling: 2, TaskRetryCeiling: 2, GuardClassHaltCeiling: 2, IdenticalFingerprintHaltCeiling: 3, UnexplainedFailuresHaltCeiling: 3, ConsecutiveFailuresHaltCeiling: 3, LaneDeferralHaltCeiling: 3, ZeroShipHalt: 2, NoWorkHandoffHaltCeiling: 4, NoWorkHandoffWindow: 12, BuildDeepEscalateAtFailures: 1, InWaveSharedFaultLanes: 3, InWaveWindowMinutes: 60, InWaveStallLines: 2, InWaveNoShipMinutes: 240, InWaveCheckIntervalSeconds: 120, InWaveMinLiveLanes: defaultCheckinStallMinLiveLanes},
		OnTaskRetryCeiling: "quarantine",
		OnSystemLevel:      "halt-loop-and-escalate",
	}
}

var floorCategories = []string{CategoryVerdictIncoherence, CategoryInfraSystemic}

func (p Policy) FailurePolicyConfig() (SystemFailurePolicy, error) {
	out := DefaultSystemFailurePolicy()
	if c := p.SystemFailurePolicy; c != nil {
		for name, cat := range c.Categories {
			if err := validateCategory(name, cat); err != nil {
				return SystemFailurePolicy{}, err
			}
			out.Categories[name] = cat
		}
		out.Thresholds = mergeThresholds(out.Thresholds, c.Thresholds)
		if c.OnTaskRetryCeiling != "" {
			out.OnTaskRetryCeiling = c.OnTaskRetryCeiling
		}
		if c.OnSystemLevel != "" {
			out.OnSystemLevel = c.OnSystemLevel
		}
	}
	def := DefaultSystemFailurePolicy()
	for _, key := range floorCategories {
		out.Categories[key] = def.Categories[key]
	}
	return out, nil
}

func mergeThresholds(base, override FailureThresholds) FailureThresholds {
	out := base
	out.RepeatCeiling = positiveOr(override.RepeatCeiling, base.RepeatCeiling)
	out.VerifiedNotLandedCeiling = positiveOr(override.VerifiedNotLandedCeiling, base.VerifiedNotLandedCeiling)
	out.TaskRetryCeiling = positiveOr(override.TaskRetryCeiling, base.TaskRetryCeiling)
	out.GuardClassHaltCeiling = positiveOr(override.GuardClassHaltCeiling, base.GuardClassHaltCeiling)
	out.IdenticalFingerprintHaltCeiling = positiveOr(override.IdenticalFingerprintHaltCeiling, base.IdenticalFingerprintHaltCeiling)
	out.UnexplainedFailuresHaltCeiling = positiveOr(override.UnexplainedFailuresHaltCeiling, base.UnexplainedFailuresHaltCeiling)
	out.ConsecutiveFailuresHaltCeiling = positiveOr(override.ConsecutiveFailuresHaltCeiling, base.ConsecutiveFailuresHaltCeiling)
	out.LaneDeferralHaltCeiling = positiveOr(override.LaneDeferralHaltCeiling, base.LaneDeferralHaltCeiling)
	out.ZeroShipHalt = positiveOr(override.ZeroShipHalt, base.ZeroShipHalt)
	out.NoWorkHandoffHaltCeiling = positiveOr(override.NoWorkHandoffHaltCeiling, base.NoWorkHandoffHaltCeiling)
	out.NoWorkHandoffWindow = positiveOr(override.NoWorkHandoffWindow, base.NoWorkHandoffWindow)
	out.BuildDeepEscalateAtFailures = positiveOr(override.BuildDeepEscalateAtFailures, base.BuildDeepEscalateAtFailures)
	return mergeInWaveThresholds(out, override)
}

func mergeInWaveThresholds(out, override FailureThresholds) FailureThresholds {
	out.InWaveSharedFaultLanes = positiveOr(override.InWaveSharedFaultLanes, out.InWaveSharedFaultLanes)
	out.InWaveWindowMinutes = positiveOr(override.InWaveWindowMinutes, out.InWaveWindowMinutes)
	out.InWaveStallLines = positiveOr(override.InWaveStallLines, out.InWaveStallLines)
	out.InWaveNoShipMinutes = positiveOr(override.InWaveNoShipMinutes, out.InWaveNoShipMinutes)
	out.InWaveCheckIntervalSeconds = positiveOr(override.InWaveCheckIntervalSeconds, out.InWaveCheckIntervalSeconds)
	out.InWaveMinLiveLanes = positiveOr(override.InWaveMinLiveLanes, out.InWaveMinLiveLanes)
	return out
}

func positiveOr(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}

func (fp SystemFailurePolicy) IsFloor(category string) bool {
	c, ok := fp.Categories[category]
	return ok && c.Floor
}

func (fp SystemFailurePolicy) RetryPolicyFor(category string) (FailureCategory, bool) {
	c, ok := fp.Categories[category]
	return c, ok
}

func (fp SystemFailurePolicy) IsSystemLevel(category string) bool {
	c, ok := fp.Categories[category]
	return ok && c.Level == LevelSystem
}

func validateCategory(name string, c FailureCategory) error {
	switch c.Level {
	case LevelSystem, LevelTask:
	default:
		return fmt.Errorf("policy: failure_policy category %q has unknown level %q (want system|task)", name, c.Level)
	}
	switch c.Action {
	case ActionHaltAndDiagnose, ActionRetryWithFix, ActionDeferOrQuarantine:
	default:
		return fmt.Errorf("policy: failure_policy category %q has unknown action %q", name, c.Action)
	}
	if c.MaxRetries < 0 {
		return fmt.Errorf("policy: failure_policy category %q max_retries must be >= 0, got %d", name, c.MaxRetries)
	}
	return nil
}
