package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/itemgatereview"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/triagecap"
)

type stubReviewer struct{ result core.ReviewResult }

func (s *stubReviewer) Review(context.Context, core.ReviewInput) core.ReviewResult { return s.result }

func shadowGate() policy.ItemGateConfig {
	return policy.ItemGateConfig{SpecStage: config.StageShadow, SizeStage: config.StageShadow, MaxFiles: 5}
}

func assertTriageChainFollowsTheItemGatePolicy(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	if err := os.MkdirAll(filepath.Join(evolveDir, "inbox"), 0o755); err != nil {
		t.Fatal(err)
	}
	policyJSON := `{"workflow": {"item_gate": {"spec": {"stage": "off"}, "size": {"max_files": 1}}}}`
	if err := os.WriteFile(filepath.Join(evolveDir, "policy.json"), []byte(policyJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	companion := `{"top_n":[{"id":"card","files":["go/a/1.go","go/a/2.go"]}]}`
	if err := os.WriteFile(filepath.Join(workspace, triagecap.TriageDecisionName()), []byte(companion), 0o644); err != nil {
		t.Fatal(err)
	}

	deps := wireOrchestratorDeps(root, evolveDir, io.Discard, routingRun{})

	if len(deps.TriageReviewers) == 0 {
		t.Fatal("wireOrchestratorDeps built no triage reviewers")
	}
	last := deps.TriageReviewers[len(deps.TriageReviewers)-1]
	center := signalcenter.New()
	last.Review(context.Background(), core.ReviewInput{
		Cycle: 3, Phase: string(core.PhaseTriage), Response: core.PhaseResponse{Verdict: core.VerdictPASS},
		Workspace: workspace, ProjectRoot: root, Signals: center,
	})
	var spec, size []signalcenter.Event
	for _, e := range center.Recent() {
		switch e.Code {
		case itemgatereview.CodeSpecGate:
			spec = append(spec, e)
		case itemgatereview.CodeSizeGate:
			size = append(size, e)
		}
	}
	if len(spec) != 0 || len(size) != 1 || size[0].Fields["cap"] != "1" || size[0].Fields["stage"] != "shadow" {
		t.Errorf("spec %d size %+v, want the policy: spec off, size at shadow with cap 1", len(spec), size)
	}
}

func TestTriageReviewers_PutTheItemGateReviewerLastAfterTheHandoffJudge(t *testing.T) {
	t.Parallel()
	handoff := &stubReviewer{result: core.ReviewResult{Approve: true}}
	cfg := config.RoutingConfig{}
	cfg.TriageCapGate, cfg.TopNGate = config.StageShadow, config.StageShadow

	got := triageReviewers(cfg, handoff, shadowGate())

	if len(got) != 4 {
		t.Fatalf("%d reviewers, want cap, topn, handoff and item gate", len(got))
	}
	if _, ok := got[0].(*triagecap.CapReviewer); !ok {
		t.Errorf("first reviewer = %T, want the capacity reviewer", got[0])
	}
	if got[2] != core.DeliverableReviewer(handoff) {
		t.Errorf("third reviewer = %T, want the handoff judge", got[2])
	}
	if _, ok := got[3].(*itemgatereview.Reviewer); !ok {
		t.Errorf("last reviewer = %T, want the item gate reviewer", got[3])
	}
}

func TestTriageReviewers_LeaveOutTheCapAndTopNReviewersAtOff(t *testing.T) {
	t.Parallel()
	handoff := &stubReviewer{result: core.ReviewResult{Approve: true}}
	got := triageReviewers(config.RoutingConfig{}, handoff, shadowGate())
	if len(got) != 2 || got[0] != core.DeliverableReviewer(handoff) {
		t.Errorf("reviewers = %v, want the handoff judge then the item gate", got)
	}
}

func TestTriageReviewers_TheItemGateReceivesTheStagesAndTheCapOfThePolicy(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve", "inbox"), 0o755); err != nil {
		t.Fatal(err)
	}
	companion := `{"top_n":[{"id":"c","files":["go/a/1.go","go/a/2.go"]}]}`
	if err := os.WriteFile(filepath.Join(workspace, triagecap.TriageDecisionName()), []byte(companion), 0o644); err != nil {
		t.Fatal(err)
	}
	gate := policy.ItemGateConfig{SpecStage: config.StageOff, SizeStage: config.StageShadow, MaxFiles: 1}
	handoff := &stubReviewer{result: core.ReviewResult{Approve: true}}
	center := signalcenter.New()
	chain := core.ChainReviewers(triageReviewers(config.RoutingConfig{}, handoff, gate)...)

	chain.Review(context.Background(), core.ReviewInput{
		Cycle: 5, Phase: string(core.PhaseTriage), Response: core.PhaseResponse{Verdict: core.VerdictPASS},
		Workspace: workspace, ProjectRoot: root, Signals: center,
	})

	var spec, size []signalcenter.Event
	for _, e := range center.Recent() {
		switch e.Code {
		case itemgatereview.CodeSpecGate:
			spec = append(spec, e)
		case itemgatereview.CodeSizeGate:
			size = append(size, e)
		}
	}
	if len(spec) != 0 || len(size) != 1 || size[0].Fields["cap"] != "1" || size[0].Fields["would_send_back"] != "true" {
		t.Errorf("spec %d size %+v, want no spec signal and one size signal with cap 1 that would send back", len(spec), size)
	}
}

func TestTriageReviewers_ARefusalBeforeTheItemGateGivesNoDecisionAndAnApprovalGivesOne(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	workspace := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve", "inbox"), 0o755); err != nil {
		t.Fatal(err)
	}
	companion := `{"top_n":[{"id":"card-one","files":["go/a/1.go"]}]}`
	if err := os.WriteFile(filepath.Join(workspace, triagecap.TriageDecisionName()), []byte(companion), 0o644); err != nil {
		t.Fatal(err)
	}
	count := func(handoff *stubReviewer) int {
		center := signalcenter.New()
		chain := core.ChainReviewers(triageReviewers(config.RoutingConfig{}, handoff, shadowGate())...)
		res := chain.Review(context.Background(), core.ReviewInput{
			Cycle: 5, Phase: string(core.PhaseTriage), Response: core.PhaseResponse{Verdict: core.VerdictPASS},
			Workspace: workspace, ProjectRoot: root, Signals: center,
		})
		if res.Approve != handoff.result.Approve {
			t.Errorf("chain approve = %v, want %v", res.Approve, handoff.result.Approve)
		}
		n := 0
		for _, e := range center.Recent() {
			if e.Code == itemgatereview.CodeSpecGate || e.Code == itemgatereview.CodeSizeGate {
				n++
			}
		}
		return n
	}
	if got := count(&stubReviewer{result: core.ReviewResult{Approve: false, Reason: "refused"}}); got != 0 {
		t.Errorf("%d decisions after a refusal, want none", got)
	}
	if got := count(&stubReviewer{result: core.ReviewResult{Approve: true}}); got != 2 {
		t.Errorf("%d decisions after an approval, want one for each rule", got)
	}
}
