package integration

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

type LaneHeads struct {
	Repo Repo
}

type LanePatchesChangedError struct {
	Cycle int
	Ref   string
	Want  []string
	Got   []string
}

func (e *LanePatchesChangedError) Error() string {
	return fmt.Sprintf("integration: the lane %s of cycle %d holds patches %v, but its record holds %v", e.Ref, e.Cycle, e.Got, e.Want)
}

func (h LaneHeads) Heads(ctx context.Context, recs []DeliverableRecord) ([]*Ejection, error) {
	var ejected []*Ejection
	for _, rec := range recs {
		ej, err := h.check(ctx, rec)
		if err != nil {
			return nil, err
		}
		if ej != nil {
			ejected = append(ejected, ej)
		}
	}
	return ejected, nil
}

func (h LaneHeads) check(ctx context.Context, rec DeliverableRecord) (*Ejection, error) {
	if rec.LaneRef == "" || rec.Console() || len(rec.Commits) == 0 {
		return nil, nil
	}
	tip, err := h.laneTip(ctx, rec.LaneRef)
	if err != nil || tip == "" {
		return nil, err
	}
	commits, err := h.Repo.LaneCommits(ctx, tip, rec.Commits[0].BaseSHA, originMainRef)
	if err != nil {
		return nil, err
	}
	got := patchIDsOf(DeliverableRecord{Commits: commits})
	want := patchIDsOf(rec)
	if slices.Equal(got, want) {
		return nil, nil
	}
	return withErr(ejectionOf(rec, CauseHead), &LanePatchesChangedError{Cycle: rec.Cycle, Ref: rec.LaneRef, Want: want, Got: got}), nil
}

func (h LaneHeads) laneTip(ctx context.Context, ref string) (string, error) {
	full := branchRef(ref)
	out, err := h.Repo.Git(ctx, h.Repo.Dir, "", "for-each-ref", "--format=%(refname) %(objectname)", full)
	if err != nil {
		return "", fmt.Errorf("integration: look up the lane %s: %w", ref, err)
	}
	for _, line := range strings.Split(out, "\n") {
		if name, sha, ok := strings.Cut(strings.TrimSpace(line), " "); ok && name == full {
			return sha, nil
		}
	}
	return "", nil
}
