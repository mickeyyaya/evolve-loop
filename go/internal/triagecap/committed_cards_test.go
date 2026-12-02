package triagecap

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func companionAt(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), TriageDecisionName())
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCommittedCards_ReadsTheCompanionInTopNOrderWithItsFiles(t *testing.T) {
	t.Parallel()
	path := companionAt(t, `{"top_n":[{"id":"b-card","files":["go/b.go/x.go","bare.go"]},{"id":"a-card","files":["go/a/a.go"]}]}`)
	got := CommittedCards("", path)
	want := []Card{{ID: "b-card", Files: []string{"go/b.go/x.go"}}, {ID: "a-card", Files: []string{"go/a/a.go"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("CommittedCards = %+v, want %+v", got, want)
	}
}

func TestCommittedCards_ACompanionCardWithNoIDIsSkipped(t *testing.T) {
	t.Parallel()
	path := companionAt(t, `{"top_n":[{"id":"","files":["go/a/a.go"]},{"id":"kept"}]}`)
	got := CommittedCards("", path)
	if len(got) != 1 || got[0].ID != "kept" {
		t.Errorf("CommittedCards = %+v, want only the card with an id", got)
	}
}

func TestCommittedCards_AnEmptyTopNIsTheTruthEvenWhenTheProseListsTheCard(t *testing.T) {
	t.Parallel()
	path := companionAt(t, `{"top_n":[],"escalate_block":[{"id":"cardfiles-routed"}]}`)
	if got := CommittedCards(cardFilesReport, path); len(got) != 0 {
		t.Errorf("CommittedCards = %+v, want no card for a routed top_n", got)
	}
}

func TestCommittedCards_ANullTopNIsPresentAndEmpty(t *testing.T) {
	t.Parallel()
	path := companionAt(t, `{"top_n":null}`)
	if got := CommittedCards(cardFilesReport, path); len(got) != 0 {
		t.Errorf("CommittedCards = %+v, want no card for a null top_n", got)
	}
}

func TestCommittedCards_ACompanionWithNoTopNKeyFallsBackToTheProse(t *testing.T) {
	t.Parallel()
	path := companionAt(t, `{"committed_floors":[]}`)
	got := CommittedCards(cardFilesReport, path)
	if len(got) != 2 || got[0].ID != "verdict-coherence-auditor-vs-egps" {
		t.Errorf("CommittedCards = %+v, want the two cards of the prose", got)
	}
}

func TestCommittedCards_AnAbsentOrBrokenCompanionGivesTheCardsOfTheProse(t *testing.T) {
	t.Parallel()
	for name, path := range map[string]string{
		"no path":                    "",
		"missing":                    filepath.Join(t.TempDir(), "absent.json"),
		"broken":                     companionAt(t, `{"top_n":`),
		"a top_n that is not a list": companionAt(t, `{"top_n":"x"}`),
	} {
		got := CommittedCards(cardFilesReport, path)
		if len(got) != 2 || !reflect.DeepEqual(got[0].Files, []string{"go/internal/phases/audit/audit.go", "go/internal/phases/audit/classify.go"}) {
			t.Errorf("%s: CommittedCards = %+v, want the prose cards with their files", name, got)
		}
	}
}

func TestCommittedCards_NothingToReadGivesNoCard(t *testing.T) {
	t.Parallel()
	if got := CommittedCards("no top_n here", ""); len(got) != 0 {
		t.Errorf("CommittedCards = %+v, want none", got)
	}
}

func TestMissingCardFilesWarning_SaysNothingAboutARoutedCard(t *testing.T) {
	t.Parallel()
	path := companionAt(t, `{"top_n":[]}`)
	artifact := "## top_n\n- routed-card: Do it - priority=H, source=scout\n"
	if msg := MissingCardFilesWarning(artifact, path); strings.TrimSpace(msg) != "" {
		t.Errorf("warning = %q, want none for a card the route removed from top_n", msg)
	}
}
