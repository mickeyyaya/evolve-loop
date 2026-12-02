package bridge

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/launchoutcome"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/llmcalls"
	evolog "github.com/mickeyyaya/evolve-loop/go/internal/log"
	"github.com/mickeyyaya/evolve-loop/go/internal/retryladder"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/tokenusage"
)

const LLMCallsLogFilename = llmcalls.Filename

type attemptLogContext struct {
	signals *signalcenter.Center
	dispatchIdentity
	callID  string
	cli     string
	agent   string
	attempt int
}

func (e *Engine) attemptContext(req core.BridgeRequest, callID string, attempt int) attemptLogContext {
	return attemptLogContext{signals: e.deps.Signals, dispatchIdentity: requestIdentity(req),
		callID: callID, cli: req.CLI, agent: req.Agent, attempt: attempt}
}

func (c attemptLogContext) event(origin string, kind signalcenter.Kind, code signalcenter.Code, reason string) signalcenter.Event {
	return signalcenter.Event{
		Cycle: c.cycle, RunID: c.runID, Phase: c.phase, Attempt: c.attempt,
		Module: signalcenter.ModuleBridge, Origin: origin, Kind: kind,
		Severity: signalcenter.SeverityWarn, Code: code, Reason: reason,
		Fields: map[string]string{"call_id": c.callID, "cli": c.cli, "agent": c.agent},
	}
}

func (c attemptLogContext) warn(code signalcenter.Code, detail string) {
	c.launchWarn("attemptLogContext.warn", "", code, detail, nil)
}

func (c attemptLogContext) tripwire(durationMS int64) {
	e := c.event("attemptLogContext.tripwire", signalcenter.KindBridgeTripwire, CodeTelemetryTripwire,
		"unmeasured successful launch: past the tripwire threshold with source=none — build a per-CLI usage collector")
	e.Fields["duration_ms"] = strconv.FormatInt(durationMS, 10)
	c.signals.Emit(e)
}

func (c attemptLogContext) launchWarn(origin, step string, code signalcenter.Code, reason string, fields map[string]string) {
	e := c.event(origin, signalcenter.KindBridgeWarning, code, reason)
	if step != "" {
		e.Fields["step"] = step
	}
	for k, v := range fields {
		e.Fields[k] = v
	}
	c.signals.Emit(e)
}

func diagnosticField(value string) string {
	return evolog.DiagnosticField(value)
}

func (e *Engine) recordModelAttempt(
	req core.BridgeRequest,
	requestedModel string,
	code int,
	start, end time.Time,
	dispatched modelDispatch,
	causeCode string,
	resp *core.BridgeResponse,
	marks ...func(*llmcalls.Record),
) attemptLogContext {
	attempt := req.Attempt
	if attempt <= 0 {
		attempt = 1
	}
	callID := llmcalls.NewCallID(start)
	logContext := e.attemptContext(req, callID, attempt)
	result, usageStatus := e.resolveAttemptTokens(req, start, end, callID, attempt)
	if usageStatus == llmcalls.UsageMeasured || usageStatus == llmcalls.UsagePartial {
		resp.Tokens = core.TokenUsage(result.Usage)
	}
	e.emitTokenWarnings(req, code, start, end, callID, attempt, result, dispatched.model)

	dispatched.source = cmp.Or(dispatched.source, llmcalls.DispatchNotStarted)
	exitCode := code
	tripwire := isTelemetryTripwire(req.CLI, code, start, end, result.Source)
	usage := result.Usage
	if usageStatus == llmcalls.UsageUnavailable || usageStatus == llmcalls.UsageResolverError {
		usage = core.TokenUsage{}
	}
	rec := llmcalls.Record{
		SchemaVersion:   llmcalls.SchemaVersion,
		CallID:          callID,
		TS:              end.UTC().Format(time.RFC3339Nano),
		StartedAt:       start.UTC().Format(time.RFC3339Nano),
		EndedAt:         end.UTC().Format(time.RFC3339Nano),
		TimingScope:     llmcalls.TimingBridgeDispatch,
		Agent:           req.Agent,
		Phase:           req.Agent,
		CLI:             req.CLI,
		Model:           requestedModel,
		RequestedModel:  requestedModel,
		DispatchedModel: dispatched.model,
		DispatchSource:  dispatched.source,
		Attempt:         attempt,
		Tokens:          usage,
		Source:          string(result.Source),
		UsageStatus:     usageStatus,
		DurationMS:      elapsedMillis(start, end),
		ExitCode:        &exitCode,
		Tripwire:        tripwire,
		FillPct:         result.FillPct,
		CauseCode:       causeCode,
		ServedModel:     result.ServedModel,
	}
	attributeToRequest(&rec, req, attempt)
	for _, mark := range marks {
		mark(&rec)
	}
	if err := llmcalls.AppendWorkspace(req.Workspace, rec); err != nil {
		logContext.warn(CodeTelemetryAppendFailed,
			fmt.Sprintf("attempt telemetry append failed: path=%s error=%v", llmcalls.Path(req.Workspace), err))
	}
	e.afterRowAppend(req, logContext, rec, result.Turns)
	return logContext
}

func (e *Engine) afterRowAppend(req core.BridgeRequest, logContext attemptLogContext, rec llmcalls.Record, turns []tokenusage.Turn) {
	e.signalUnattributedRow(req, logContext, rec)
	writeTurnSidecar(req.Workspace, logContext, rec, turns)
}

func writeTurnSidecar(workspace string, logContext attemptLogContext, row llmcalls.Record, turns []tokenusage.Turn) {
	if len(turns) == 0 {
		return
	}
	lines := make([]llmcalls.Turn, len(turns))
	var sum core.TokenUsage
	for i, t := range turns {
		lines[i] = llmcalls.Turn{Index: t.Index, TS: t.Timestamp, Tokens: t.Usage, PromptTokens: t.PromptTokens, Tools: t.Tools}
		sum.Input += t.Usage.Input
		sum.Output += t.Usage.Output
		sum.CacheRead += t.Usage.CacheRead
		sum.CacheWrite += t.Usage.CacheWrite
	}
	if sum != row.Tokens {
		logContext.warn(CodeTurnSumMismatch,
			fmt.Sprintf("turn sum differs from the llm-calls row: turns=%+v row=%+v", sum, row.Tokens))
	}
	if err := llmcalls.AppendTurns(workspace, row.CallID, lines); err != nil {
		logContext.warn(CodeTurnAppendFailed, "turn sidecar append failed: "+err.Error())
	}
}

func elapsedMillis(start, end time.Time) (millis *int64) {
	duration := end.Sub(start).Milliseconds()
	if duration >= 0 {
		millis = &duration
	}
	return millis
}

func attributeToRequest(rec *llmcalls.Record, req core.BridgeRequest, attempt int) {
	rec.Cycle = req.Cycle
	rec.RunID = req.RunID
	rec.Profile = req.Profile
	rec.Purpose = attemptPurpose(req, attempt)
	stamp := core.ExperimentStampFromWorkspace(req.Workspace)
	rec.Experiments, rec.ConfigHash, rec.HarnessVersion = stamp.Arms, stamp.ConfigHash, stamp.HarnessVersion
}

func attemptPurpose(req core.BridgeRequest, attempt int) string {
	switch {
	case req.CorrectionDirective != "":
		return llmcalls.PurposeContractCorrection
	case attempt > 1:
		return llmcalls.PurposeRetry
	}
	return llmcalls.PurposeFirst
}

func (e *Engine) signalUnattributedRow(req core.BridgeRequest, logContext attemptLogContext, rec llmcalls.Record) {
	if e.deps.TokenAttributionStage != "enforce" || rec.Cycle != 0 || !strings.HasPrefix(filepath.Base(req.Workspace), "cycle-") {
		return
	}
	event := logContext.event("Engine.signalUnattributedRow", signalcenter.KindBridgeWarning, CodeTokensRowUnattributed,
		"llm-calls row written in a cycle workspace without a cycle number: "+req.Workspace)
	event.Module = signalcenter.ModuleTokens
	logContext.signals.Emit(event)
}

func (e *Engine) resolveAttemptTokens(req core.BridgeRequest, start, end time.Time, callID string, attempt int) (tokenusage.Result, llmcalls.UsageStatus) {
	if e.deps.TokenResolver == nil {
		return tokenusage.Result{Source: tokenusage.SourceNone, FillPct: tokenusage.FillPctUnmeasured}, llmcalls.UsageUnavailable
	}
	var eventsLogPath, scrollback string
	if req.Workspace != "" {
		if req.Agent != "" {
			eventsLogPath = filepath.Join(req.Workspace, req.Agent+"-events.ndjson")
		}
		if data, err := os.ReadFile(filepath.Join(req.Workspace, "tmux-final-scrollback.txt")); err == nil {
			scrollback = string(data)
		}
	}
	result, err := e.deps.TokenResolver(manifestTokenWindow(tokenusage.Window{
		Worktree: req.Worktree, ArtifactPath: req.ArtifactPath,
		EventsLogPath: eventsLogPath, Scrollback: scrollback, Driver: req.CLI,
		Start: start, End: end,
	}))
	if err != nil {
		(e.attemptContext(req, callID, attempt)).warn(CodeTokenResolverFailed, "token resolver failed: "+err.Error())
		return tokenusage.Result{Source: tokenusage.SourceNone, FillPct: tokenusage.FillPctUnmeasured}, llmcalls.UsageResolverError
	}
	status := llmcalls.UsageUnavailable
	switch result.Source {
	case tokenusage.SourceTranscript, tokenusage.SourceEventsResult, tokenusage.SourceAgyConversation:
		status = llmcalls.UsageMeasured
	case tokenusage.SourceScrollbackPeak:
		status = llmcalls.UsagePartial
	default:
		result.FillPct = tokenusage.FillPctUnmeasured
	}
	return normalizeAttemptMeasurement(result, status)
}

func normalizeAttemptMeasurement(result tokenusage.Result, status llmcalls.UsageStatus) (tokenusage.Result, llmcalls.UsageStatus) {
	if invalidTokenUsage(result.Usage) {
		result.Usage = core.TokenUsage{}
		result.FillPct = tokenusage.FillPctUnmeasured
		result.Warn = joinMeasurementWarning(result.Warn, "token resolver returned a negative counter; usage discarded as unavailable")
		status = llmcalls.UsageUnavailable
	}
	if invalidTokenUsage(result.PeakUsage) || result.PeakPromptTokens < 0 {
		result.PeakUsage = core.TokenUsage{}
		result.PeakPromptTokens = 0
		result.Warn = joinMeasurementWarning(result.Warn, "token resolver returned invalid peak context counters; contributor detail discarded")
	}
	if math.IsNaN(result.FillPct) || math.IsInf(result.FillPct, 0) || result.FillPct < tokenusage.FillPctUnmeasured {
		result.FillPct = tokenusage.FillPctUnmeasured
		result.Warn = joinMeasurementWarning(result.Warn, "token resolver returned an invalid context-fill value; fill recorded as unavailable")
	}
	return result, status
}

func invalidTokenUsage(usage core.TokenUsage) bool {
	return usage.Input < 0 || usage.Output < 0 || usage.CacheRead < 0 || usage.CacheWrite < 0
}

func joinMeasurementWarning(existing, addition string) string {
	if existing == "" {
		return addition
	}
	return existing + "; " + addition
}

func (e *Engine) emitTokenWarnings(req core.BridgeRequest, code int, start, end time.Time, callID string, attempt int, result tokenusage.Result, picked string) {
	logContext := e.attemptContext(req, callID, attempt)
	logContext.servedModelCheck(picked, result.ServedModel)
	if result.Warn != "" {
		logContext.warn(CodeTokenUsageWarning, result.Warn)
	}
	contributors := result.Usage
	if result.PeakPromptTokens != 0 {
		contributors = result.PeakUsage
	}
	if warning := tokenusage.FillWarnWithContributors(req.Agent, result.FillPct, defaultIfZero(e.deps.ContextFillWarnPct, defaultContextFillWarnPct), contributors); warning != "" {
		logContext.warn(CodeContextFillHigh, warning)
	}
	if isTelemetryTripwire(req.CLI, code, start, end, result.Source) {
		logContext.tripwire(end.Sub(start).Milliseconds())
	}
}

func isTelemetryTripwire(cli string, code int, start, end time.Time, source tokenusage.Source) bool {
	return code == ExitOK && end.Sub(start) > tripwireSuccessThreshold && source == tokenusage.SourceNone && tokenusage.HasCollector(manifestTokenWindow(tokenusage.Window{Driver: cli}).Collector)
}

func (e *Engine) recordTokenUsage(req core.BridgeRequest, model string, code int, start time.Time, resp *core.BridgeResponse) {
	e.recordModelAttempt(req, model, code, start, e.deps.Now(), modelDispatch{}, launchoutcome.CauseCode(code, ""), resp)
}

func markTry(run launchRun, try *retryladder.Try) func(*llmcalls.Record) {
	return func(rec *llmcalls.Record) {
		try.Mark(rec)
		rec.Effort = run.effort
		rec.ServedModel = cmp.Or(rec.ServedModel, run.servedModel)
	}
}

func observeLaunchEffort(deps Deps, effort string) {
	if deps.onLaunchEffort != nil {
		deps.onLaunchEffort(effort)
	}
}

func observeServedModel(deps Deps, model string) {
	if deps.onServedModel != nil {
		deps.onServedModel(model)
	}
}

func manifestTokenWindow(w tokenusage.Window) tokenusage.Window {
	m, err := LoadManifest(w.Driver)
	if err != nil {
		return w
	}
	w.Collector, w.ContextWindow, w.TokenLineRegex = m.Collectors[CollectorTokens], m.ContextWindow, m.TokenLineRegex
	return w
}
