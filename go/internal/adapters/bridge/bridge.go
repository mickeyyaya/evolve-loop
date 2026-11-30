// Package bridge adapts the in-process bridge.Engine to the core.Bridge port
// and assembles the prompt each phase agent receives.
// See docs/architecture/packages/internal-adapters-bridge.md.
package bridge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	gobridge "github.com/mickeyyaya/evolve-loop/go/internal/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/bypass"
	"github.com/mickeyyaya/evolve-loop/go/internal/clihealth"
	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/guidance"
	"github.com/mickeyyaya/evolve-loop/go/internal/log"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/promptboundary"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/skilloverlay"
	"github.com/mickeyyaya/evolve-loop/go/internal/tokenusage"
)

const (
	PolicyRecommendedOrFirst = "recommended_or_first"
	PolicyEscalate           = "escalate"
	PolicyAutoYes            = "auto_yes"
)

const policyBlockRecommendedOrFirst = "## Subagent Interactive Policy (recommended_or_first)\n\n" +
	"If you would invoke AskUserQuestion or any equivalent interactive prompt, instead\n" +
	"auto-resolve as follows:\n" +
	"- Pick the option labeled \"(Recommended)\" if present.\n" +
	"- Otherwise pick the first listed option.\n" +
	"- Record the resolution in your output as: `Auto-picked: <choice> (policy: recommended-or-first)`.\n" +
	"- Never block on operator input; the loop is autonomous.\n\n---\n\n"

const policyBlockAutoYes = "## Subagent Interactive Policy (auto_yes)\n\n" +
	"For any binary yes/no prompt that would otherwise block, choose \"yes\" and note\n" +
	"the resolution in your output as: `Auto-picked: yes (policy: auto_yes)`.\n" +
	"For multi-option prompts, defer to recommended-or-first:\n" +
	"- Pick the option labeled \"(Recommended)\" if present.\n" +
	"- Otherwise pick the first listed option.\n" +
	"Never block on operator input; the loop is autonomous.\n\n---\n\n"

type Adapter struct {
	engineFactory       func(env map[string]string) core.Bridge
	onStopReview        func(cycle int, phase, action, reason string)
	resolver            phasecontract.Resolver
	signals             *signalcenter.Center
	phaseIO             config.Stage
	recoveryStage       string
	fatalPaneStage      string
	envStage            string
	sandboxMode         string
	envDrops            *gobridge.EnvDropLog
	bridgeConfig        policy.BridgePolicy
	efforts             policy.EffortTable
	floors              policy.Floors
	contextFillWarnPct  int
	paneCaptureMaxBytes int
	bootTimeoutStore    *clihealth.Store
}

func New() *Adapter {
	return &Adapter{
		engineFactory: func(env map[string]string) core.Bridge {
			return gobridge.NewEngine(gobridge.Deps{Env: env, TokenResolver: tokenusage.HostResolver(env)})
		},
		resolver: phasecontract.BuiltinResolver{},
		envDrops: &gobridge.EnvDropLog{},
	}
}

func NewDefault(projectRoot string, signals *signalcenter.Center) *Adapter {
	a := New()
	a.signals = signals
	pol, err := policy.Load(filepath.Join(projectRoot, ".evolve", "policy.json"))
	if err == nil {
		a.bridgeConfig = pol.BridgeConfig()
		a.efforts = pol.Efforts()
		a.floors = pol.Floors()
		a.contextFillWarnPct = pol.ContextFillConfig().WarnThresholdPct
	}
	a.recoveryStage, a.fatalPaneStage = pol.BridgeRecoveryStages()
	a.envStage = pol.IsolationEnvStage()
	a.sandboxMode = pol.SandboxConfig().SandboxMode()
	a.paneCaptureMaxBytes = pol.AttemptPostmortemConfig().MaxPaneCaptureBytes
	a.bootTimeoutStore = clihealth.NewStore(projectRoot, nil)
	emitCredentialOptIns(signals, a.bridgeConfig, time.Now())
	a.engineFactory = func(env map[string]string) core.Bridge {
		return gobridge.NewEngine(a.productionEngineDeps(env))
	}
	return a
}

func emitCredentialOptIns(signals *signalcenter.Center, cfg policy.BridgePolicy, at time.Time) {
	for _, o := range []struct {
		name string
		on   bool
	}{
		{"bridge.allow_anthropic_base_url", cfg.AllowAnthropicBaseURL},
		{"bridge.allow_openai_api_key", cfg.AllowOpenAIAPIKey},
	} {
		if o.on {
			bypass.Emit(signals, bypass.Use{Name: o.name, Reason: "policy.json passes the credential to each LLM cell", Actor: "policy.json", Origin: "NewDefault", At: at})
		}
	}
}

func (a *Adapter) productionEngineDeps(env map[string]string) gobridge.Deps {
	return gobridge.Deps{
		Env:                   env,
		BootTimeoutStore:      a.bootTimeoutStore,
		BootTimeoutS:          a.bridgeConfig.BootTimeoutS,
		ArtifactTimeoutS:      a.bridgeConfig.ArtifactTimeoutS,
		ArtifactMaxExtends:    a.bridgeConfig.ArtifactMaxExtends,
		IdleCheckpointGraceS:  a.bridgeConfig.IdleCheckpointGraceS,
		PhaseArtifactTimeoutS: a.bridgeConfig.PhaseArtifactTimeouts(),
		SubmitResendSchedule:  a.bridgeConfig.SubmitResendSchedule(),
		MaxConcurrent:         a.bridgeConfig.MaxConcurrent,
		Efforts:               a.efforts,
		ScrollbackLines:       a.bridgeConfig.ScrollbackLines,
		TokenResolver:         tokenusage.HostResolver(env),
		ContextFillWarnPct:    a.contextFillWarnPct,
		PaneCaptureMaxBytes:   a.paneCaptureMaxBytes,
		RecoveryStage:         a.recoveryStage,
		FatalPaneStage:        a.fatalPaneStage,
		EnvStage:              a.envStage,
		SandboxMode:           a.sandboxMode,
		AllowAnthropicBaseURL: a.bridgeConfig.AllowAnthropicBaseURL,
		AllowOpenAIAPIKey:     a.bridgeConfig.AllowOpenAIAPIKey,
		EnvDrops:              a.envDrops,
		Signals:               a.signals,
		CorroborateWall:       gobridge.DefaultWallCorroborator(nil, os.Stderr),
		ModelChain:            gobridge.ModelChainFor(a.bridgeConfig.ModelFailoverOn()),
		Floors:                a.floors,
	}
}

func (a *Adapter) BootTimeoutStoreWired() bool {
	return a.bootTimeoutStore != nil
}

func (a *Adapter) SetOnStopReview(fn func(cycle int, phase, action, reason string)) {
	a.onStopReview = fn
}

func (a *Adapter) SetContractResolver(r phasecontract.Resolver) {
	if r == nil {
		r = phasecontract.BuiltinResolver{}
	}
	a.resolver = r
}

func (a *Adapter) SetPhaseIOStage(stage config.Stage) {
	a.phaseIO = stage
}

func (a *Adapter) SetRecoveryStage(stage string) {
	a.recoveryStage = stage
}

func (a *Adapter) SetSandboxOff() { a.sandboxMode = config.SandboxModeOff }

func (a *Adapter) SetFatalPaneStage(stage string) {
	a.fatalPaneStage = stage
}

func (a *Adapter) ComposePrompt(req core.BridgeRequest) (core.BridgeRequest, error) {
	if err := validate(req); err != nil {
		return core.BridgeRequest{}, err
	}
	inproc := req
	contractID := req.Agent
	if req.Contract != "" {
		contractID = req.Contract
		if _, ok := a.contractResolver().Resolve(contractID); !ok {
			return core.BridgeRequest{}, fmt.Errorf("bridge: deliverable contract %q not registered", contractID)
		}
	}
	body := a.injectContract(injectCorrection(req.Prompt, req.CorrectionDirective), contractID, req.ArtifactPath, req.Workspace)
	withPolicy := injectPolicyPrefix(body, resolvePolicy(req.ProjectRoot, req.Agent, req.InteractivePolicy))
	rules, err := rulesFor(req)
	if err != nil {
		return core.BridgeRequest{}, err
	}
	withRules := injectRulesPrefix(withPolicy, rules)
	withSkills := injectSkillOverlays(withRules, req)
	inproc.Prompt = injectOperatorDirectives(withSkills, req.OperatorDirectives)
	return inproc, nil
}

func (a *Adapter) Launch(ctx context.Context, req core.BridgeRequest) (core.BridgeResponse, error) {
	inproc, err := a.ComposePrompt(req)
	if err != nil {
		return core.BridgeResponse{}, err
	}
	if a.onStopReview != nil {
		deps := a.productionEngineDeps(req.Env)
		deps.OnStopReview = stopReviewFor(req.Cycle, a.onStopReview)
		return gobridge.NewEngine(deps).Launch(ctx, inproc)
	}
	return a.engineFactory(req.Env).Launch(ctx, inproc)
}

func stopReviewFor(cycle int, cb func(cycle int, phase, action, reason string)) func(phase, action, reason string) {
	return func(phase, action, reason string) { cb(cycle, phase, action, reason) }
}

func (a *Adapter) Probe(ctx context.Context) (core.BridgeProbe, error) {
	return a.engineFactory(nil).Probe(ctx)
}

func validate(req core.BridgeRequest) error { return gobridge.ValidateRequest(req) }

func resolvePolicy(projectRoot string, agent string, profilePolicy string) string {
	pol := policy.InteractivePolicyFor(projectRoot, agent)
	if pol != "recommended_or_first" {
		return pol
	}
	if profilePolicy != "" {
		return profilePolicy
	}
	return PolicyRecommendedOrFirst
}

func injectPolicyPrefix(prompt, policy string) string {
	switch policy {
	case PolicyEscalate:
		return prompt
	case PolicyAutoYes:
		return policyBlockAutoYes + prompt
	default:
		return policyBlockRecommendedOrFirst + prompt
	}
}

func (a *Adapter) contractResolver() phasecontract.Resolver {
	resolver := a.resolver
	if resolver == nil {
		resolver = phasecontract.BuiltinResolver{}
	}
	return resolver
}

func (a *Adapter) injectContract(prompt, contractID, artifactPath, workspace string) string {
	resolver := a.contractResolver()
	c, ok := resolver.Resolve(contractID)
	if !ok {
		if artifactPath == "" {
			return prompt
		}
		c = phasecontract.Contract{Phase: contractID, AgentName: contractID, ArtifactName: filepath.Base(artifactPath)}
		return prompt + phasecontract.RenderContractFooter(c, artifactPath)
	}
	includePhaseIO := a.phaseIO >= config.StageAdvisory
	return phasecontract.RenderContractBlockStage(c, includePhaseIO) + prompt + phasecontract.RenderContractTail(c, artifactPath, workspace)
}

var ErrNoProjectRoot = errors.New("an inject seat needs a ProjectRoot to read the L0 rules")

func rulesFor(req core.BridgeRequest) (string, error) {
	file, err := gobridge.InstructionFile(req.CLI)
	if err != nil {
		return "", err
	}
	if file != gobridge.InstructionInject {
		return req.SystemPrompt, nil
	}
	if req.ProjectRoot == "" {
		return "", fmt.Errorf("bridge: cli=%s has instruction_file %q: %w", req.CLI, file, ErrNoProjectRoot)
	}
	l0, err := guidance.L0Region(req.ProjectRoot)
	if err != nil {
		return "", fmt.Errorf("bridge: inject L0 for cli=%s: %w", req.CLI, err)
	}
	if req.SystemPrompt == "" {
		return l0, nil
	}
	return l0 + "\n\n" + req.SystemPrompt, nil
}

func injectRulesPrefix(prompt, rules string) string {
	if rules == "" {
		return prompt
	}
	return "## Rules\n\n" + rules + "\n\n---\n\n" + prompt
}

func injectSkillOverlays(prompt string, req core.BridgeRequest) string {
	if req.ProjectRoot == "" || len(req.Skills) == 0 {
		return prompt
	}
	skillsDir := filepath.Join(req.ProjectRoot, "skills")
	overlay, missing := skilloverlay.Materialize(skillsDir, req.Skills)
	for _, m := range missing {
		log.Diag().Warnf("[bridge] WARN skill-overlay: configured skill %q for phase %q not found under %s — dispatched WITHOUT it (check policy.json overlays + skills registry)\n", m, req.Agent, skillsDir)
	}
	if overlay == "" {
		return prompt
	}
	return overlay + "---\n\n" + prompt
}

func injectCorrection(prompt, directive string) string {
	if directive == "" {
		return prompt
	}
	return promptboundary.Place(prompt, "### Correction\n\n"+directive+"\n\n### Cycle facts\n")
}

func injectOperatorDirectives(prompt, directives string) string {
	if directives == "" {
		return prompt
	}
	return directives + "\n\n---\n\n" + prompt
}

func SetModelCatalogDirFn(fn func() string) {
	gobridge.SetModelCatalogDirFn(fn)
}

func (a *Adapter) SignalsWired() bool { return a.signals != nil }

func (a *Adapter) Signals() *signalcenter.Center {
	if a == nil {
		return nil
	}
	return a.signals
}
