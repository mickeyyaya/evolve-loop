package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/storage"
	"github.com/mickeyyaya/evolve-loop/go/internal/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/convergence"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const (
	convergenceUsage         = "usage: evolve convergence decide --input <rounds.json> [--json] | evolve convergence metrics [--json] <rounds.json> [<rounds.json>...]"
	exitConvergenceBad       = 10
	exitConvergenceEscalated = 11
	exitConvergenceRead      = 2
	exitConvergenceWrite     = 1
)

var (
	errConvergenceUsage     = errors.New(convergenceUsage)
	errConvergenceStateRead = errors.New("read host state")
)

type convergenceRequest struct {
	input  string
	asJSON bool
}

func runConvergence(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	return runConvergenceWithRoot(args, envOrCwd("EVOLVE_PROJECT_ROOT"), stdout, stderr)
}

func runConvergenceWithRoot(args []string, root string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "metrics" {
		return runConvergenceMetrics(args[1:], stdout, stderr)
	}
	if len(args) == 0 || args[0] != "decide" {
		fmt.Fprintln(stderr, "evolve convergence: "+convergenceUsage)
		return exitConvergenceBad
	}
	req, err := parseConvergenceArgs(args[1:], stderr)
	if err != nil {
		fmt.Fprintf(stderr, "evolve convergence decide: %v\n", err)
		return exitConvergenceBad
	}
	cfg, err := loadConvergenceConfig(root, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "convergence decide: %v\n", err)
		return exitConvergenceRead
	}
	in, err := readConvergenceInput(req.input, root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "convergence decide: %v\n", err)
		if errors.Is(err, errConvergenceStateRead) {
			return exitConvergenceRead
		}
		return exitConvergenceBad
	}
	d := convergence.Decide(in)
	impact := "informational: stage " + cfg.Stage + ", the decision output and the exit code do not change"
	if cfg.Stage == "enforce" {
		impact = "blocked: stage enforce, the verb exits 11 and the subject gets no further fix round"
	}
	code, parts, escalated := core.ConvergenceEscalationSignal(d.Action, "convergence-decide: convergence decision", in.Subject, in.Blocks, in.Redesigns, in.Round, req.input, impact)
	if escalated {
		fmt.Fprintf(stderr, "convergence decide: %s: %s\n", code, parts.Text())
	}
	if req.asJSON {
		if rc := encodeConvergenceDecision(d, stdout, stderr); rc != 0 {
			return rc
		}
	} else {
		fmt.Fprint(stdout, convergenceText(d, in))
	}
	if escalated && cfg.Stage == "enforce" {
		return exitConvergenceEscalated
	}
	return 0
}

func parseConvergenceArgs(args []string, stderr io.Writer) (convergenceRequest, error) {
	var req convergenceRequest
	fs := flag.NewFlagSet("convergence decide", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&req.input, "input", "", "the rounds.json the decision reads (schema: docs/operations/runtime-reference.md)")
	fs.BoolVar(&req.asJSON, "json", false, "print the decision as JSON")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 || req.input == "" {
		return req, errConvergenceUsage
	}
	return req, nil
}

func loadConvergenceConfig(root string, stderr io.Writer) (policy.ConvergenceConfig, error) {
	pol, err := policy.Load(filepath.Join(root, ".evolve", "policy.json"))
	if err != nil {
		return policy.ConvergenceConfig{}, err
	}
	cfg := pol.ConvergenceConfig()
	for _, warning := range cfg.Warnings {
		fmt.Fprintf(stderr, "convergence decide: WARN %s\n", warning)
	}
	return cfg, nil
}

func readConvergenceInput(path, root string, cfg policy.ConvergenceConfig) (convergence.Input, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return convergence.Input{}, err
	}
	in, err := convergence.Parse(data)
	if err != nil {
		return convergence.Input{}, fmt.Errorf("%s: %w", path, err)
	}
	if in.Loop != convergence.LoopConsoleLane {
		return convergence.Input{}, fmt.Errorf("%s: loop %q: the verb decides loop %q only; the pipeline loops call convergence.Decide in process "+
			"(audit-repair and explanation-reauthor: V5, code-review: V6, cycle: V10, inbox-item: V11, ship-recovery: V12)", path, in.Loop, convergence.LoopConsoleLane)
	}
	in.Config = cfg
	if in.Headroom, err = tierTables(in.Fixer.Family, in.Judge.Family); err != nil {
		return convergence.Input{}, err
	}
	if err := in.Validate(); err != nil {
		return convergence.Input{}, fmt.Errorf("%s: %w", path, err)
	}
	if in.Subject != "" {
		st, err := storage.New(filepath.Join(root, ".evolve")).ReadState(context.Background())
		if err != nil {
			return convergence.Input{}, fmt.Errorf("%w: %v", errConvergenceStateRead, err)
		}
		counts := st.BlockCounts[in.Subject]
		in.Blocks, in.Redesigns = counts.Blocks, counts.Redesigns
	}
	return in, nil
}

func tierTables(families ...string) (convergence.HeadroomTable, error) {
	table := convergence.HeadroomTable{}
	for _, family := range families {
		if family == "" || table[family] != nil {
			continue
		}
		m, err := bridge.LoadManifest(family)
		if err != nil {
			return nil, fmt.Errorf("tier table for family %q: %w", family, err)
		}
		if len(m.ModelTierMap) == 0 {
			return nil, fmt.Errorf("tier table for family %q: its driver manifest declares no model_tier_map", family)
		}
		tiers := map[string]convergence.ModelEffort{}
		for tier, model := range m.ModelTierMap {
			tiers[tier] = convergence.ModelEffort{Model: model}
		}
		table[family] = tiers
	}
	return table, nil
}

func encodeConvergenceDecision(d convergence.Decision, stdout, stderr io.Writer) int {
	return encodeConvergenceJSON("decide", d, stdout, stderr)
}

func encodeConvergenceJSON(verb string, v any, stdout, stderr io.Writer) int {
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(stderr, "convergence %s: encode: %v\n", verb, err)
		return exitConvergenceWrite
	}
	return 0
}

func convergenceText(d convergence.Decision, in convergence.Input) string {
	var b strings.Builder
	fmt.Fprintf(&b, "convergence: %s after round %d: %s (rung %d, bar %s)\n", in.Loop, in.Round, d.Action, d.Rung, d.BlockingBar)
	fmt.Fprintf(&b, "land round: %d\n", d.LandRound)
	writeConvergenceLine(&b, "verify-only", yesWhen(d.VerifyOnly))
	writeConvergenceLine(&b, "fresh context", yesWhen(d.FreshContext))
	writeConvergenceLine(&b, "fixer raise", raiseText(d.FixerRaise))
	writeConvergenceLine(&b, "judge raise", raiseText(d.JudgeRaise))
	writeConvergenceLine(&b, "split", d.SplitComponent)
	writeConvergenceLine(&b, "defer", strings.Join(d.Defer, ", "))
	writeConvergenceLine(&b, "file", strings.Join(d.File, ", "))
	writeConvergenceLine(&b, "redesign", strings.Join(d.Redesign, ", "))
	b.WriteString("reasons:\n")
	for _, reason := range d.Reasons {
		b.WriteString("  " + reason + "\n")
	}
	return b.String()
}

func writeConvergenceLine(b *strings.Builder, label, value string) {
	if value != "" {
		fmt.Fprintf(b, "%s: %s\n", label, value)
	}
}

func yesWhen(on bool) string {
	if on {
		return "yes"
	}
	return ""
}

func raiseText(t convergence.TierEffort) string {
	if t == (convergence.TierEffort{}) {
		return ""
	}
	return fmt.Sprintf("%s %s (%s)", t.Family, t.Tier, strings.TrimSpace(t.Model+" "+t.Effort))
}

func init() {
	registerVerb(subcommand{Name: "convergence", Summary: "The convergence policy (ADR-0126): convergence decide | metrics", Group: "run", Run: runConvergence})
}
