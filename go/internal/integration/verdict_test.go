package integration

import (
	"slices"
	"testing"
)

func TestDisagreements_NamesMembersWhoseShadowStatusContradictsLanded(t *testing.T) {
	t.Parallel()
	rec := WaveRecord{Members: map[int]MemberState{
		9:  {Status: MemberComposed, Landed: false},
		3:  {Status: MemberComposed, Landed: true},
		5:  {Status: MemberConflicted, Landed: true},
		7:  {Status: MemberConflictedBaseAhead, Landed: true},
		8:  {Status: MemberConflicted, Landed: false},
		11: {Status: MemberPending, Landed: true},
		12: {Status: MemberFailed, Landed: false},
	}}
	if got, want := Disagreements(rec), []int{5, 7, 9}; !slices.Equal(got, want) {
		t.Fatalf("Disagreements = %v, want %v", got, want)
	}
}

func TestDisagreements_IsEmptyWithoutMembers(t *testing.T) {
	t.Parallel()
	if got := Disagreements(WaveRecord{}); len(got) != 0 {
		t.Fatalf("Disagreements = %v, want none", got)
	}
}
