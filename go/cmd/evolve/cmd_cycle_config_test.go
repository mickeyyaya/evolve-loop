package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func nonTestSourcesMatching(t *testing.T, re *regexp.Regexp) []string {
	t.Helper()
	var hits []string
	for _, f := range sharedModuleFiles(t) {
		if strings.HasPrefix(f.Rel, "internal/config/") {
			continue
		}
		if re.Match(f.Src) {
			hits = append(hits, f.Rel)
		}
	}
	return hits
}

func TestRoutingConfigLoader_ConstructionSitesArePinned(t *testing.T) {
	t.Parallel()
	want := []string{
		"cmd/evolve/cmd_cycle_config.go",
		"internal/router/policy.go",
	}
	hits := nonTestSourcesMatching(t, regexp.MustCompile(`\bconfig\.New\(`))
	if !reflect.DeepEqual(hits, want) {
		t.Fatalf("config.New( belongs to the composition root and PolicyForProject's caller-wired loader alone, want %v, found in %v", want, hits)
	}
}

func TestCenterlessConfigLoadSitesArePinned(t *testing.T) {
	t.Parallel()
	want := []string{
		"cmd/evolve/cmd_cycle_config.go",
		"cmd/evolve/cmd_solution.go",
		"internal/kerneltest/fixture.go",
	}
	hits := nonTestSourcesMatching(t, regexp.MustCompile(`\bconfig\.Load\(`))
	if !reflect.DeepEqual(hits, want) {
		t.Fatalf("the Center-less config.Load( facade has exactly these sites: a new site must be declared here or wire a Loader, want %v, found in %v", want, hits)
	}
}

func TestRegistryPathSpelling_HasOneNonTestHome(t *testing.T) {
	t.Parallel()
	hits := nonTestSourcesMatching(t, regexp.MustCompile(`"docs",\s*"architecture",\s*"phase-registry\.json"`))
	if len(hits) != 0 {
		t.Fatalf("the docs/architecture/phase-registry.json join belongs to config.RegistryPath alone; re-inlined at %v", hits)
	}
}

func TestCmdCycle_NoHandWrittenConfigWarnLineAndLaddersLiveInTheSeam(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(src), `"[config] WARN`) {
			t.Errorf("%s still renders config warnings by hand; the Center's StderrSink renders config.warning", name)
		}
		defines := strings.Contains(string(src), "func parseGateStage(") || strings.Contains(string(src), "func parseRouterStage(")
		if defines && name != "cmd_cycle_config.go" {
			t.Errorf("%s defines a stage ladder; the forwarders live in cmd_cycle_config.go", name)
		}
	}
	seam, err := os.ReadFile("cmd_cycle_config.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{"func parseGateStage(", "config.GateStage(", "func parseRouterStage(", "config.RouterStage("} {
		if !strings.Contains(string(seam), needle) {
			t.Errorf("cmd_cycle_config.go must forward onto the leaf's ladders: missing %s", needle)
		}
	}
}

func TestPolicyStagesOf_ProjectsThePolicyAccessors(t *testing.T) {
	t.Parallel()
	pol := policy.Policy{
		Gates:            &policy.GatesPolicy{ContractGate: "shadow", EvalGate: "off", TriageCapGate: "shadow", ReviewGate: "enforce", TopNGate: "off"},
		Recovery:         &policy.RecoveryPolicy{PhaseRecovery: "enforce", SpineFloor: "shadow", FatalPane: "shadow"},
		Router:           &policy.RouterPolicy{RouterReplan: "advisory", RoutingJudge: true, ReconDigest: true, ReplanDepth: 4},
		ParallelEvaluate: &policy.ParallelEvaluatePolicy{Stage: "shadow", Concurrency: 7},
	}
	got := policyStagesOf(pol.GatesConfig(), pol.RecoveryConfig(), pol.RouterConfig(), pol.ParallelEvaluateConfig())
	want := config.PolicyStages{
		ContractGate: "shadow", EvalGate: "off", TriageCapGate: "shadow", TopNGate: "off", ReviewGate: "enforce",
		PhaseRecovery: "enforce", SpineFloor: "shadow", FatalPane: "shadow", RouterReplan: "advisory", ParallelEvaluate: "shadow",
		ParallelEvaluateConcurrency: 7, RoutingJudge: true, ReconDigest: true, RePlanMaxDepth: 4,
		IdenticalRebase: "shadow",
	}
	if got != want {
		t.Fatalf("policyStagesOf:\n got %+v\nwant %+v", got, want)
	}
}

func TestPolicyStagesOf_CarriesTheIdenticalRebaseStage(t *testing.T) {
	t.Parallel()
	pol := policy.Policy{Gates: &policy.GatesPolicy{IdenticalRebase: &policy.IdenticalRebasePolicy{Stage: "enforce"}}}

	got := policyStagesOf(pol.GatesConfig(), pol.RecoveryConfig(), pol.RouterConfig(), pol.ParallelEvaluateConfig())
	cfg, _ := config.New().ApplyPolicyStages(config.RoutingConfig{}, got)

	if got.IdenticalRebase != "enforce" {
		t.Errorf("PolicyStages.IdenticalRebase = %q, want the policy value enforce", got.IdenticalRebase)
	}
	if cfg.IdenticalRebase != config.StageEnforce {
		t.Errorf("the routing config reads %v, want enforce: core reads the stage from o.cfg", cfg.IdenticalRebase)
	}
	unset := policy.Policy{}
	if def := policyStagesOf(unset.GatesConfig(), unset.RecoveryConfig(), unset.RouterConfig(), unset.ParallelEvaluateConfig()); def.IdenticalRebase != "shadow" {
		t.Errorf("an unset key carries %q, want shadow", def.IdenticalRebase)
	}
}

func TestGateDefaults_PolicyIsSingleAuthority(t *testing.T) {
	t.Parallel()
	pol := policy.Policy{}
	loader := wiredRoutingConfigLoader(nil)
	cfg, _ := loader.Load(filepath.Join(t.TempDir(), "absent.json"))
	cfg, ws := loader.ApplyPolicyStages(cfg, policyStagesOf(pol.GatesConfig(), pol.RecoveryConfig(), pol.RouterConfig(), pol.ParallelEvaluateConfig()))
	if len(ws) != 0 {
		t.Fatalf("warnings = %+v, want none", ws)
	}
	for name, got := range map[string]config.Stage{
		"EvalGate": cfg.EvalGate, "ContractGate": cfg.ContractGate, "TriageCapGate": cfg.TriageCapGate, "TopNGate": cfg.TopNGate,
	} {
		if got != config.StageEnforce {
			t.Errorf("%s = %v, want StageEnforce from the policy projection", name, got)
		}
	}
}

func TestWireOrchestratorDeps_ConfigWarningRendersAndIsDurable(t *testing.T) {
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	if err := os.MkdirAll(evolveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reg := config.RegistryPath(root)
	if err := os.MkdirAll(filepath.Dir(reg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reg, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	console := captureConsole(func(c io.Writer) { wireOrchestratorDeps(root, evolveDir, c, routingRun{}) })
	for _, want := range []string{"[config] config.warning WARN CONFIG_REGISTRY_MALFORMED", "origin=Loader.Load", "step=registry", "phase registry malformed"} {
		if !strings.Contains(console, want) {
			t.Errorf("the root console must carry %q:\n%s", want, console)
		}
	}
	if strings.Contains(console, "[config] WARN registry-malformed:") || strings.Contains(console, "cycle=") {
		t.Errorf("the old hand-written line and a cycle stamp must not appear:\n%s", console)
	}
	data, err := os.ReadFile(filepath.Join(evolveDir, "signals.ndjson"))
	if err != nil || !strings.Contains(string(data), `"code":"CONFIG_REGISTRY_MALFORMED"`) {
		t.Errorf("the cycle-less signal is durable under <evolveDir>: %v %s", err, data)
	}
}

func TestWireSimulateOrchestrator_CenterTopologyRendersConfigWarnings(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	if err := os.MkdirAll(evolveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	reg := config.RegistryPath(root)
	if err := os.MkdirAll(reg, 0o755); err != nil {
		t.Fatal(err)
	}
	var console bytes.Buffer
	d := wireSimulateOrchestrator(root, evolveDir, &console)
	if out := console.String(); strings.Contains(out, "[config]") {
		t.Fatalf("wiring the --simulate root must not load the registry (it resolves no RoutingConfig); a config line rendered: %q", out)
	}
	l := config.New(config.WithSignals(func() *signalcenter.Center { return d.Signals }))
	if _, ws := l.Load(reg); len(ws) != 1 || ws[0].Code != "registry-unreadable" {
		t.Fatalf("warnings: %+v", ws)
	}
	if out := console.String(); !strings.Contains(out, "[config]") || !strings.Contains(out, "CONFIG_REGISTRY_UNREADABLE") || !strings.Contains(out, "origin=Loader.Load") {
		t.Fatalf("the console sink renders the unit's WARN under --simulate: %q", out)
	}
	if data, err := os.ReadFile(filepath.Join(evolveDir, "signals.ndjson")); err != nil || !strings.Contains(string(data), `"code":"CONFIG_REGISTRY_UNREADABLE"`) {
		t.Errorf("the cycle-less signal is durable: %v %s", err, data)
	}
}

func TestSolutionCmd_MalformedRegistryPrintsTheRegistryWarning(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	reg := config.RegistryPath(root)
	if err := os.MkdirAll(filepath.Dir(reg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reg, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := dispatch([]string{"solution", "check", "some-slug", "--project-root", root}, nil, &out, &errb)
	if code != 2 || !strings.Contains(errb.String(), "evolve solution: registry warning [registry-malformed]: phase registry malformed") || !strings.Contains(errb.String(), "declares no config.deliverable_kinds.document") {
		t.Fatalf("exit %d, stderr:\n%s", code, errb.String())
	}
}

type fakeBridgeStageSink struct {
	phaseIO             config.Stage
	recovery, fatalPane string
}

func (f *fakeBridgeStageSink) SetPhaseIOStage(s config.Stage) { f.phaseIO = s }
func (f *fakeBridgeStageSink) SetRecoveryStage(s string)      { f.recovery = s }
func (f *fakeBridgeStageSink) SetFatalPaneStage(s string)     { f.fatalPane = s }

func TestWireBridgeStages_ForwardsEachDialOnItsOwnSetter(t *testing.T) {
	t.Parallel()
	var cfg config.RoutingConfig
	cfg.PhaseIO, cfg.PhaseRecovery, cfg.FatalPane = config.StageAdvisory, config.StageShadow, config.StageEnforce
	var sink fakeBridgeStageSink
	wireBridgeStages(&sink, cfg)
	if sink.phaseIO != config.StageAdvisory || sink.recovery != "shadow" || sink.fatalPane != "enforce" {
		t.Fatalf("wireBridgeStages forwarded phaseIO=%v recovery=%q fatalPane=%q, want advisory/shadow/enforce",
			sink.phaseIO, sink.recovery, sink.fatalPane)
	}
}

func TestWireBridgeStages_IsTheRootsOnlyStageForwarding(t *testing.T) {
	t.Parallel()
	for _, re := range []string{`\.SetPhaseIOStage\(`, `\.SetRecoveryStage\(`, `\.SetFatalPaneStage\(`} {
		hits := nonTestSourcesMatching(t, regexp.MustCompile(re))
		if len(hits) != 1 || hits[0] != "cmd/evolve/cmd_cycle_config.go" {
			t.Errorf("%s belongs to cmd/evolve/cmd_cycle_config.go alone, found in %v", re, hits)
		}
	}
	hits := nonTestSourcesMatching(t, regexp.MustCompile(`\bwireBridgeStages\(`))
	want := []string{"cmd/evolve/cmd_cycle.go", "cmd/evolve/cmd_cycle_config.go"}
	if !reflect.DeepEqual(hits, want) {
		t.Errorf("wireBridgeStages( must be defined in cmd_cycle_config.go and called by cmd_cycle.go, found in %v", hits)
	}
}

func TestWarnRetiredControls_NamesThePolicyKeyForEachSetName(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	warnRetiredControls(&out, []string{"EVOLVE_ROUTING_MODE=static", "EVOLVE_PROJECT_ROOT=/r"})
	want := "[policy] WARN EVOLVE_ROUTING_MODE is set, but the pipeline does not read it (ADR-0156 I-16): use policy.json router.routing_mode\n"
	if out.String() != want {
		t.Errorf("warning = %q, want %q", out.String(), want)
	}
}
