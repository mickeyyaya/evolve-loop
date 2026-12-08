package inboxcurator

import (
	"maps"
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
)

func duplicateInputs() Inputs {
	dup := poolOpenItem()
	dup.ID, dup.Path, dup.CreatedAt = "rolling-pool-again", "z.json", "2027-01-01T00:00:00Z"
	return Inputs{Open: []inboxbatch.Item{poolOpenItem(), dup}, Thresholds: Thresholds{Refuse: 0.5}, Backstop: true, MinShare: 2, HasTest: testsIn()}
}

func TestCurate_ARepeatJudgmentProposalIsNotRepublished(t *testing.T) {
	t.Parallel()
	in := duplicateInputs()

	first := Curate(in)
	seen := Remember(nil, first, in.Open)
	second := Curate(in)

	if len(first) != 1 || first[0].Deterministic || first[0].Kind != ProposeMerge {
		t.Fatalf("Curate = %+v, want one judgment merge", first)
	}
	if IsRepeat(first[0], nil) {
		t.Errorf("the first judgment proposal is a repeat, want it published")
	}
	if !IsRepeat(second[0], seen) {
		t.Errorf("the same proposal on the same inputs is not a repeat, want it suppressed")
	}
	in.Open[1].Acceptance = append(slices.Clone(in.Open[1].Acceptance), "extra unrelated criterion about gardening")
	changed := Curate(in)
	if len(changed) != 1 || changed[0].Evidence[0] == first[0].Evidence[0] || IsRepeat(changed[0], seen) {
		t.Errorf("a proposal with changed inputs = %+v, want one new proposal that is published again", changed)
	}
}

func TestIsRepeat_OnlyAJudgmentProposalWithTheSameDigestRepeats(t *testing.T) {
	t.Parallel()
	base := Proposal{Kind: ProposeMerge, ID: "a", Target: "b", Reason: "r", Evidence: []string{"e1", "e2"}}
	seen := Remember(nil, []Proposal{base}, nil)
	det := base
	det.Deterministic = true
	reason := base
	reason.Reason = "r2"
	evidence := base
	evidence.Evidence = []string{"e1", "e3"}
	target := base
	target.Target = "c"
	joined := base
	joined.Evidence = []string{"e1e2"}
	cases := map[string]struct {
		p    Proposal
		want bool
	}{
		"the same proposal":       {base, true},
		"a deterministic twin":    {det, false},
		"a changed reason":        {reason, false},
		"a changed evidence":      {evidence, false},
		"a changed target":        {target, false},
		"evidence that is joined": {joined, false},
	}
	for name, tc := range cases {
		if got := IsRepeat(tc.p, seen); got != tc.want {
			t.Errorf("%s: IsRepeat = %v, want %v", name, got, tc.want)
		}
	}
}

func TestRemember_KeepsPriorEntriesAndSkipsDeterministicProposals(t *testing.T) {
	t.Parallel()
	kept := Proposal{Kind: ProposeMerge, ID: "kept"}
	prior := map[string]string{kept.Key(): "digest"}
	judgment := Proposal{Kind: ProposeMerge, ID: "a", Reason: "r"}
	det := Proposal{Kind: ProposeConsume, ID: "b", Deterministic: true}

	got := Remember(prior, []Proposal{judgment, det}, openIDs("kept"))

	want := map[string]string{kept.Key(): "digest", judgment.Key(): judgment.Digest()}
	if !maps.Equal(got, want) {
		t.Errorf("Remember = %v, want %v", got, want)
	}
	if len(prior) != 1 {
		t.Errorf("Remember changed its input: %v", prior)
	}
}

func openIDs(ids ...string) []inboxbatch.Item {
	items := make([]inboxbatch.Item, len(ids))
	for i, id := range ids {
		items[i] = inboxbatch.Item{ID: id}
	}
	return items
}

func TestRemember_DropsTheEntriesOfItemsThatAreNoLongerOpen(t *testing.T) {
	t.Parallel()
	open := Proposal{Kind: ProposeMerge, ID: "open"}
	closed := Proposal{Kind: ProposeMerge, ID: "closed"}
	prior := map[string]string{open.Key(): "d1", closed.Key(): "d2"}

	got := Remember(prior, nil, openIDs("open"))

	if want := map[string]string{open.Key(): "d1"}; !maps.Equal(got, want) {
		t.Errorf("Remember = %v, want only the entry of the open item %v", got, want)
	}
	if len(Remember(prior, nil, nil)) != 0 {
		t.Errorf("Remember with no open item kept an entry")
	}
}

func TestRemember_ATargetChangeReplacesTheEntryAndRepublishes(t *testing.T) {
	t.Parallel()
	first := Proposal{Kind: ProposeMerge, ID: "a", Target: "b", Reason: "r"}
	moved := first
	moved.Target = "c"

	seen := Remember(Remember(nil, []Proposal{first}, openIDs("a")), []Proposal{moved}, openIDs("a"))

	if len(seen) != 1 || first.Key() != moved.Key() {
		t.Errorf("seen = %v, want one entry for (kind, id)", seen)
	}
	if IsRepeat(first, seen) || !IsRepeat(moved, seen) {
		t.Errorf("a target change must republish once and then repeat")
	}
}
