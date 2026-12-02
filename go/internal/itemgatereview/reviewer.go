package itemgatereview

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/itemgate"
	"github.com/mickeyyaya/evolve-loop/go/internal/triagecap"
)

type Config struct {
	SpecStage config.Stage
	SizeStage config.Stage
	MaxFiles  int
}

type Reviewer struct {
	cfg Config
	log io.Writer
}

func NewReviewer(c Config) *Reviewer {
	return &Reviewer{cfg: c, log: os.Stderr}
}

func (r *Reviewer) logf(format string, args ...any) {
	fmt.Fprintf(r.log, format+"\n", args...)
}

func (r *Reviewer) Review(_ context.Context, in core.ReviewInput) core.ReviewResult {
	approve := core.ReviewResult{Approve: true}
	if in.Phase != string(core.PhaseTriage) || in.Response.Verdict != core.VerdictPASS {
		return approve
	}
	if r.cfg.SpecStage == config.StageOff && r.cfg.SizeStage == config.StageOff {
		return approve
	}
	artifact, _ := os.ReadFile(filepath.Join(in.Workspace, triagecap.TriageArtifactName()))
	cards := triagecap.CommittedCards(string(artifact), filepath.Join(in.Workspace, triagecap.TriageDecisionName()))
	items, err := r.loadItems(in)
	if err != nil {
		r.logf("[item-gate] WARN %v; no decision recorded for this triage report", err)
		return approve
	}
	for _, card := range cards {
		r.judgeCard(in, card, items)
	}
	return approve
}

func (r *Reviewer) loadItems(in core.ReviewInput) (map[string]inboxbatch.Item, error) {
	scan, err := inboxbatch.ScanOpenAndClaimed(filepath.Join(in.ProjectRoot, ".evolve", "inbox"), in.Cycle)
	if err != nil {
		return nil, err
	}
	for _, w := range scan.Warnings {
		r.logf("[item-gate] WARN inbox: %s", w.String())
	}
	byID := make(map[string]inboxbatch.Item, len(scan.Items))
	for _, it := range scan.Items {
		if _, taken := byID[it.ID]; !taken {
			byID[it.ID] = it
		}
	}
	return byID, nil
}

func (r *Reviewer) judgeCard(in core.ReviewInput, card triagecap.Card, items map[string]inboxbatch.Item) {
	item, found := items[card.ID]
	if !found {
		r.logf("[item-gate] WARN card %s has no inbox item; the spec rule cannot judge it", card.ID)
	}
	d := itemgate.Judge(itemgate.Input{
		Acceptance: item.Acceptance,
		ItemFiles:  item.Files,
		Interface:  item.Interface,
		CardFiles:  card.Files,
		IsDocument: item.DeliverableKind == config.DeliverableKindDocument,
		ItemFound:  found,
	}, itemgate.Config{MaxFiles: r.cfg.MaxFiles})
	if r.cfg.SpecStage != config.StageOff {
		emitSpecDecision(in, r.cfg.SpecStage, card.ID, d.Spec)
	}
	if r.cfg.SizeStage != config.StageOff {
		emitSizeDecision(in, r.cfg.SizeStage, card.ID, d.Size)
	}
}
