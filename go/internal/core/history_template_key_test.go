package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHistoryTemplateName_DifferentCommittedContentNeverSharesAName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		a, b map[string]string
	}{
		{"same path, different text", map[string]string{"x.go": "package a\n"}, map[string]string{"x.go": "package b\n"}},
		{"same text, different path", map[string]string{"x.go": "package a\n"}, map[string]string{"y.go": "package a\n"}},
		{"extra file", map[string]string{"x.go": "package a\n"}, map[string]string{"x.go": "package a\n", "y.go": "package a\n"}},
		{"text moved between files", map[string]string{"a": "bc", "d": "e"}, map[string]string{"a": "b", "d": "ce"}},
		{"path and text boundary", map[string]string{"ab": "c"}, map[string]string{"a": "bc"}},
		{"empty against one empty file", map[string]string{}, map[string]string{"x.go": ""}},
	}
	for _, tc := range cases {
		if historyTemplateName(tc.a) == historyTemplateName(tc.b) {
			t.Errorf("%s: both contents share the template name %q", tc.name, historyTemplateName(tc.a))
		}
	}
}

func TestHistoryTemplateName_TheSameContentKeepsOneNameWhateverTheMapOrder(t *testing.T) {
	t.Parallel()
	committed := map[string]string{"x.go": historyBase, "y.go": historySecond, "z.go": historyTrimmed}
	first := historyTemplateName(committed)
	for i := 0; i < 20; i++ {
		rebuilt := map[string]string{}
		for path, text := range committed {
			rebuilt[path] = text
		}
		if got := historyTemplateName(rebuilt); got != first {
			t.Fatalf("the same content got %q after %q", got, first)
		}
	}
	if !strings.HasPrefix(first, "core-history-floor-") {
		t.Errorf("the name %q lacks the core-history-floor- prefix", first)
	}
}

func TestNewCommittedHistoryLane_EachCommittedContentKeepsItsOwnRepo(t *testing.T) {
	t.Parallel()
	contents := []string{"package a\n", "package b\n"}
	for _, want := range contents {
		lane := newCommittedHistoryLane(t, map[string]string{"x.go": want}, nil)
		got, err := os.ReadFile(filepath.Join(lane.repo.Dir, "x.go"))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("a lane committed with %q holds %q", want, got)
		}
	}
}
