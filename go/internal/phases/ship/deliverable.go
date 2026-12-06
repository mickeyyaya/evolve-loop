package ship

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	codeIntegrationDelivered signalcenter.Code = "SHIP_INTEGRATION_DELIVERED"
	codeIntegrationComposed                    = integration.CodeComposed
	codeIntegrationEjected                     = integration.CodeEjected
	codeIntegrationFlushed                     = integration.CodeFlushed
	codeIntegrationMerged                      = integration.CodeMerged
	codeIntegrationReverted  signalcenter.Code = "SHIP_INTEGRATION_REVERTED"
)

func init() {
	for c, doc := range map[signalcenter.Code]string{
		codeIntegrationDelivered: "a fleet lane delivered its record to the wave integration (kind ship.delivered). At enforce, lane ship stopped before main. Fields: fields.wave, fields.cycle, fields.commits, fields.record",
		codeIntegrationComposed:  "a deliverable composed onto the integration branch and passed its L1 gates; fields.wave, fields.cycle and fields.batch name it",
		codeIntegrationEjected:   "a deliverable went back to its lane. fields.cause names why (conflict, gate, or proof); fields.paths lists conflicted paths. fields.brief_file holds the long brief path",
		codeIntegrationFlushed:   "a batch PR opened; fields.trigger names the flush trigger and fields.pr the PR",
		codeIntegrationMerged:    "a deliverable merged into main by the fast-forward of its batch (kind ship.merged); fields.cycle names the cycle, fields.pr the batch PR and fields.tip the tested tip",
		codeIntegrationReverted:  "the check after a merge reverted one cycle commit alone; fields.cycle names it and fields.commit the reverted commit",
	} {
		signalcenter.RegisterCode(signalcenter.ModuleShip, c, doc)
	}
}

type Integration struct {
	Stage     string
	Wave      string
	Risk      string
	InboxRank int
	Scope     []string
	Deps      []string
}

func (o *Options) integrationDir() string {
	return integration.WaveDir(o.ProjectRoot, o.Integration.Wave)
}

func (o *Options) deliverEnforced() bool {
	return o.Integration != nil && o.Integration.Stage == policy.FleetIntegrationEnforce
}

func (s *worktreeShip) deliver(commit, pending string) (bool, error) {
	if s.opts.Integration == nil {
		return false, nil
	}
	if err := requireShipWindow(s.ctx, s.result); err != nil {
		return false, err
	}
	enforce := s.opts.deliverEnforced()
	rec, path, err := s.writeDeliverable(commit)
	if err != nil {
		if !enforce {
			s.logf("[ship] WARN: deliverable record not written: %v - the ship lands as before", err)
			return false, nil
		}
		class := core.ShipClassTransient
		if errors.Is(err, integration.ErrRecordExists) {
			class = core.ShipClassIntegrity
		}
		return false, shipErr(core.CodeStateIO, class, core.StageAtomicShip,
			"ship: deliverable record not written, so ship delivered nothing: "+err.Error(), "commit", commit)
	}
	s.emitDelivered(rec, path)
	if !enforce {
		return false, nil
	}
	if err := s.moveLaneRef(pending); err != nil {
		return false, err
	}
	s.result.CommitSHA = commit
	s.result.Delivered = true
	s.logf("[ship] DELIVERED: %s holds the record of cycle %d; ship stops before %s", path, rec.Cycle, s.branch)
	return true, nil
}

func (s *worktreeShip) writeDeliverable(commit string) (integration.DeliverableRecord, string, error) {
	rec, err := s.buildDeliverable(commit)
	if err != nil {
		return rec, "", err
	}
	writePolicy := integration.ReplaceExisting
	if s.opts.deliverEnforced() {
		writePolicy = integration.WriteOnce
	}
	path, err := integration.WriteRecordWith(s.opts.integrationDir(), rec, writePolicy)
	return rec, path, err
}

func (s *worktreeShip) buildDeliverable(commit string) (integration.DeliverableRecord, error) {
	o, in := s.opts, s.opts.Integration
	rec := integration.DeliverableRecord{
		Wave:        in.Wave,
		Cycle:       o.CycleID,
		Trailer:     integration.CycleTrailer(o.CycleID),
		Audit:       integration.AuditBinding{TreeSHA: o.internalAuditBoundTreeSHA, ArtifactSHA: o.internalAuditArtifactSHA},
		Scope:       in.Scope,
		Deps:        in.Deps,
		InboxRank:   in.InboxRank,
		Risk:        in.Risk,
		DeliveredAt: s.deliveredAt(),
	}
	if cid, ok, err := cycleIDForShip(o); err == nil && ok {
		rec.Cycle, rec.Trailer = cid, integration.CycleTrailer(cid)
	}
	list, err := captureGitOutputAtDir(s.ctx, o, s.worktree, "rev-list", "--reverse", o.WorktreeBaseSHA+".."+commit)
	if err != nil {
		return rec, err
	}
	repo := integration.Repo{Dir: s.worktree, Git: shipGit(o)}
	for _, sha := range strings.Fields(list) {
		patch, err := repo.PatchID(s.ctx, sha)
		if err != nil {
			return rec, err
		}
		rec.Commits = append(rec.Commits, integration.CommitIdentity{SHA: sha, BaseSHA: o.WorktreeBaseSHA, PatchID: patch})
	}
	return rec, nil
}

func (s *worktreeShip) deliveredAt() time.Time {
	return s.opts.clock()
}

func shipGit(opts *Options) integration.GitFunc {
	return func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		if stdin == "" {
			return captureGitOutputAtDir(ctx, opts, dir, args...)
		}
		var out strings.Builder
		exit, err := opts.runStdin(ctx, "git", args, strings.NewReader(stdin), &out, io.Discard)
		if err != nil || exit != 0 {
			return "", errors.Join(fmt.Errorf("git %s exited %d", strings.Join(args, " "), exit), err)
		}
		return out.String(), nil
	}
}

func (s *worktreeShip) emitDelivered(rec integration.DeliverableRecord, path string) {
	s.opts.Signals.Emit(signalcenter.Event{
		Cycle: rec.Cycle, RunID: s.opts.RunID, Phase: "ship", Module: signalcenter.ModuleShip, Origin: "deliver",
		Kind: signalcenter.KindShipDelivered, Code: codeIntegrationDelivered, Severity: signalcenter.SeverityInfo,
		Reason: "cycle " + strconv.Itoa(rec.Cycle) + " delivered its record to wave " + rec.Wave,
		Fields: map[string]string{"wave": rec.Wave, "cycle": strconv.Itoa(rec.Cycle), "commits": strconv.Itoa(len(rec.Commits)), "record": path},
	})
}

func landedByIdentity(ctx context.Context, opts *Options, sha string, refs ...string) bool {
	if opts.Integration == nil {
		return false
	}
	cid, ok, err := cycleIDForShip(opts)
	if err != nil || !ok {
		return false
	}
	rec, found := integration.RecordForCommit(opts.ProjectRoot, cid, sha)
	if !found {
		return false
	}
	repo := integration.Repo{Dir: opts.ProjectRoot, Git: shipGit(opts)}
	for _, ref := range refs {
		if repo.LandedOnRef(ctx, rec, ref) {
			return true
		}
	}
	return false
}
