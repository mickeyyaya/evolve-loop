package inboxmover

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxmover/lifecycle"
)

var (
	ErrClaimHeld     = errors.New("inboxmover: the holding cycle can still use its claim")
	ErrClaimConflict = lifecycle.ErrClaimConflict
)

type HeldClaim struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	Duplicate bool   `json:"duplicate"`
	Holder    Holder `json:"holder"`
}

type EmptyClaimDir struct {
	Path   string `json:"path"`
	Holder Holder `json:"holder"`
}

type ClaimSurvey struct {
	Claims    []HeldClaim      `json:"claims"`
	EmptyDirs []EmptyClaimDir  `json:"empty_dirs"`
	Parked    []ParkedConflict `json:"parked_origin_conflicts"`
}

type ParkedConflict struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	Cycle int    `json:"cycle"`
}

type ClaimOutcome string

const (
	ClaimReleased         ClaimOutcome = "released"
	ClaimDuplicateRemoved ClaimOutcome = "duplicate-removed"
	ClaimNotHeld          ClaimOutcome = "not-claimed"
	ClaimRootKept         ClaimOutcome = "root-kept"
	ClaimClaimKept        ClaimOutcome = "claim-kept"
)

type KeepCopy = lifecycle.KeepCopy

const (
	KeepRoot  = lifecycle.KeepRoot
	KeepClaim = lifecycle.KeepClaim
)

type claimReleaser func(m *lifecycle.Mover, taskID string, loc Location, reason string) (lifecycle.ClaimReleaseResult, error)

type ClaimRelease struct {
	ID         string       `json:"id"`
	Cycle      int          `json:"cycle"`
	Outcome    ClaimOutcome `json:"outcome"`
	Path       string       `json:"path"`
	Holder     Holder       `json:"holder"`
	ParkedPath string       `json:"parked_path,omitempty"`
}

func SurveyClaims(opts Options) (ClaimSurvey, error) {
	opts, err := opts.resolved()
	if err != nil {
		return ClaimSurvey{}, err
	}
	list, err := lifecycle.ListClaims(opts.InboxDir)
	if err != nil {
		return ClaimSurvey{}, err
	}
	judge := newHolderJudge(opts)
	parked, err := lifecycle.ListParkedConflicts(opts.InboxDir)
	if err != nil {
		return ClaimSurvey{}, err
	}
	survey := ClaimSurvey{Claims: []HeldClaim{}, EmptyDirs: []EmptyClaimDir{}, Parked: []ParkedConflict{}}
	for _, p := range parked {
		survey.Parked = append(survey.Parked, ParkedConflict{ID: p.ID, Path: p.Path, Cycle: p.Cycle})
	}
	for _, it := range list.Items {
		survey.Claims = append(survey.Claims, HeldClaim{ID: it.ID, Path: it.Path, Duplicate: it.Duplicate, Holder: judge.classify(it.Cycle)})
	}
	for _, dir := range list.EmptyDirs {
		survey.EmptyDirs = append(survey.EmptyDirs, EmptyClaimDir{Path: dir.Path, Holder: judge.classify(dir.Cycle)})
	}
	return survey, nil
}

func ReleaseClaim(opts Options, taskID, reason string) (ClaimRelease, error) {
	return releaseJudged(opts, taskID, reason, (*lifecycle.Mover).ReleaseClaim)
}

func ReleaseClaimKeeping(opts Options, taskID, reason string, keep KeepCopy) (ClaimRelease, error) {
	return releaseJudged(opts, taskID, reason, func(m *lifecycle.Mover, taskID string, loc Location, reason string) (lifecycle.ClaimReleaseResult, error) {
		return m.ReleaseClaimKeeping(taskID, loc, keep, reason)
	})
}

func releaseJudged(opts Options, taskID, reason string, release claimReleaser) (ClaimRelease, error) {
	opts, err := opts.resolved()
	if err != nil {
		return ClaimRelease{}, err
	}
	taskID, reason = strings.TrimSpace(taskID), strings.TrimSpace(reason)
	if taskID == "" || reason == "" {
		return ClaimRelease{}, fmt.Errorf("%w: release requires a task id and a reason", ErrBadArgs)
	}
	loc, err := Locate(opts.InboxDir, taskID)
	if err != nil {
		return ClaimRelease{}, err
	}
	if loc.Cycle == 0 {
		return ClaimRelease{ID: taskID, Outcome: ClaimNotHeld, Path: loc.Path}, nil
	}
	holder := newHolderJudge(opts).classify(loc.Cycle)
	if holder.Keeps() {
		return ClaimRelease{}, fmt.Errorf("%w: %s is held by cycle %d (%s: %s)", ErrClaimHeld, taskID, loc.Cycle, holder.Verdict, holder.Reason)
	}
	return releaseHeld(opts, taskID, loc, holder, reason, release)
}

func ReleaseStaleClaims(opts Options, reason string) ([]ClaimRelease, error) {
	opts, err := opts.resolved()
	if err != nil {
		return nil, err
	}
	list, err := lifecycle.ListClaims(opts.InboxDir)
	if err != nil {
		return nil, err
	}
	judge := newHolderJudge(opts)
	released := []ClaimRelease{}
	var errs []error
	for _, it := range list.Items {
		if _, delivered := deliveredAt(opts.InboxDir, it.ID); delivered {
			continue
		}
		holder := judge.classify(it.Cycle)
		if holder.Keeps() {
			continue
		}
		rel, err := releaseHeld(opts, it.ID, it.Location, holder, reason+": "+holder.Reason, (*lifecycle.Mover).ReleaseClaim)
		if err == nil && holder.Evidence.Closeout != "" {
			opts.warnSealedClaim(rel, holder)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("release %s from cycle %d: %w", it.ID, it.Cycle, err))
			continue
		}
		released = append(released, rel)
	}
	return released, errors.Join(errs...)
}

func releaseHeld(opts Options, taskID string, loc Location, holder Holder, reason string, release claimReleaser) (ClaimRelease, error) {
	m, err := opts.mover()
	if err != nil {
		return ClaimRelease{}, err
	}
	res, err := release(m, taskID, loc, reason)
	if err != nil {
		return ClaimRelease{}, err
	}
	rel := ClaimRelease{ID: taskID, Cycle: loc.Cycle, Outcome: claimOutcome(res), Path: res.Path, Holder: holder, ParkedPath: res.ParkedPath}
	opts.emitReleased(rel, reason)
	return rel, nil
}

func claimOutcome(res lifecycle.ClaimReleaseResult) ClaimOutcome {
	switch {
	case res.Duplicate:
		return ClaimDuplicateRemoved
	case res.Kept == KeepRoot:
		return ClaimRootKept
	case res.Kept == KeepClaim:
		return ClaimClaimKept
	}
	return ClaimReleased
}

type Absorbed = lifecycle.Absorbed

const (
	AbsorbDropped = lifecycle.AbsorbDropped
	AbsorbParked  = lifecycle.AbsorbParked
)

func AbsorbRootCopies(opts Options) ([]Absorbed, error) {
	return withMover(opts, func(m *lifecycle.Mover) ([]Absorbed, error) { return m.AbsorbRootCopies() })
}
