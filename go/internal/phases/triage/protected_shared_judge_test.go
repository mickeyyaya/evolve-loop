package triage

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
)

func TestForbiddenFileOf_AgreesWithTheSharedInboxbatchJudge(t *testing.T) {
	t.Parallel()
	judge := func(p string) bool { return strings.HasPrefix(p, "gate/") }
	cases := [][]string{
		{"docs/a.md", "gate/x.go", "gate/y.go"},
		{"docs/a.md", "src/b.go"},
		{"gate/first.go"},
		{"docs/a.md", "gate/sub/"},
	}
	for _, files := range cases {
		line := "- card-a: text — priority=H, files={" + strings.Join(files, ";") + "}, source=inbox"

		gotPath, gotHit := forbiddenFileOf(line, judge)

		want := inboxbatch.FirstProtected(files, judge)
		if gotPath != want || gotHit != (want != "") {
			t.Errorf("files %v: triage = (%q, %v), shared judge = %q", files, gotPath, gotHit, want)
		}
		body, err := json.Marshal(map[string]any{"id": "a", "fix": "change " + strings.Join(files, " ")})
		if err != nil {
			t.Fatal(err)
		}
		var it inboxbatch.Item
		if err := json.Unmarshal(body, &it); err != nil {
			t.Fatal(err)
		}
		if got := it.ProtectedReach(judge, nil); got != want {
			t.Errorf("files %v: route-lane judge = %q, shared judge = %q", files, got, want)
		}
	}
}
