package core

import (
	"fmt"
	"maps"
	"strconv"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclespend"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	CodeCycleSpendLimit signalcenter.Code = cyclespend.SignalCode

	StageKeyCycleSpend = "workflow.cycle_spend.stage"

	spendLimitReason = "spend_limit"
)

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleCycle, CodeCycleSpendLimit, "cycle spend passed a workflow.cycle_spend limit at a phase boundary (ADR-0158 decisions 14-16). fields.decision is over (the first boundary past a limit, at both stages), would_stop (shadow, at the first failed audit with a retro edge) or stop (enforce, at that same stop point; a passing audit still ships). fields.stage is shadow or enforce; fields.partial is true if ledger load was incomplete. Fields: limit, value, max, phase; on would_stop and stop also would_stop, llm_minutes, fresh_tokens, cache_read_tokens, audit_rounds (the chain record also holds unmeasured_calls; the signal is at the field cap)")
}

func (cr *cycleRun) checkCycleSpend() {
	cfg := cr.o.workflowConfig.CycleSpend
	if cfg.Stage == config.StageOff || cr.current == PhaseRetro || cr.current == PhaseShip {
		return
	}
	spend, err := cyclespend.Read(cr.cs.WorkspacePath)
	if err != nil {
		fmt.Fprintf(cr.o.errOut(), "[orchestrator] WARN cycle spend: %v; the limits read the part that loaded\n", err)
	}
	spend.AuditRounds = cr.cs.AuditDispatches
	d := cyclespend.Decide(spend, cfg.Limits, cyclespend.Facts{
		Enforce:    cfg.Stage == config.StageEnforce,
		Failed:     cr.lastVerdict == VerdictFAIL,
		RetroLegal: cr.o.sm.CanTransition(cr.current, PhaseRetro),
		OverSeen:   cr.spendLimitSeen,
		StopSeen:   cr.spendLimitStopped,
	})
	switch d.Action {
	case cyclespend.ActionNone:
	case cyclespend.ActionOver:
		cr.spendLimitSeen = true
		cr.emitSpendLimit(spendCheck{cfg.Stage, d, spend, err != nil})
	default:
		cr.spendLimitStopped = true
		cr.emitSpendLimit(spendCheck{cfg.Stage, d, spend, err != nil})
		if d.Action == cyclespend.ActionStop {
			cr.scheduledNext = PhaseRetro
			if cr.result.TerminationReason != CycleTerminationHandedOff {
				cr.sealHandedOff(&cr.result, cr.phaseTimings, repairHandoffReasonPrefix+spendLimitReason+": "+d.Summary()+"; salvage "+cr.cs.ActiveWorktree)
			}
		}
	}
}

type spendCheck struct {
	stage    config.Stage
	decision cyclespend.Decision
	spend    cyclespend.Spend
	partial  bool
}

func (cr *cycleRun) emitSpendLimit(c spendCheck) {
	stage, d, spend, partial := c.stage, c.decision, c.spend, c.partial
	fields := map[string]string{
		"stage": stage.String(), cyclespend.FieldDecision: d.Action, "limit": d.Limit, "value": d.Value, "max": d.Max,
		"phase": string(cr.current), "partial": strconv.FormatBool(partial),
	}
	if d.Action != cyclespend.ActionOver {
		fields["would_stop"] = "true"
		fields["llm_minutes"] = strconv.FormatFloat(spend.LLMMinutes(), 'f', 1, 64)
		fields["fresh_tokens"] = strconv.FormatInt(spend.FreshTokens, 10)
		fields["cache_read_tokens"] = strconv.FormatInt(spend.CacheReadTokens, 10)
		fields["audit_rounds"] = strconv.Itoa(spend.AuditRounds)
		record := maps.Clone(fields)
		record["unmeasured_calls"] = strconv.Itoa(spend.UnmeasuredCalls)
		cr.o.recordStage(cr.cycle, StageKeyCycleSpend, record)
	}
	cr.o.signals.Emit(signalcenter.Event{
		Cycle: cr.cycle, RunID: cr.o.signalRunID(), Phase: string(cr.current),
		Module: signalcenter.ModuleCycle, Origin: "cycleRun.checkCycleSpend", Kind: signalcenter.KindPhaseOutcome,
		Severity: signalcenter.SeverityWarn, Code: CodeCycleSpendLimit,
		Reason: "cycle spend (" + stage.String() + "): " + d.Action + " on " + d.Summary(),
		Fields: fields,
	})
}
