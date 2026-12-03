package lifecycle

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func existingPaths(present ...string) func(string) bool {
	return func(p string) bool { return slices.Contains(present, strings.TrimSuffix(p, "/")) }
}

func TestMover_RouteLane_ChecksTheFixTextNotOnlyTheDeclaredFiles(t *testing.T) {
	t.Parallel()
	const landing = "go/internal/phases/ship/landing/intent.go"
	protected := func(p string) bool { return strings.HasPrefix(p, "go/internal/phases/ship/landing") }
	for name, tc := range map[string]struct {
		body   string
		want   error
		exists func(string) bool
	}{
		"a protected path in the fix text": {
			`{"id":"x","kind":"bug","files":["docs/plans/p.md"],"fix":"change ` + landing + `"}`,
			ErrConsoleRouted, nil,
		},
		"a protected path in the acceptance": {
			`{"id":"x","kind":"bug","files":["docs/plans/p.md"],"acceptance":["` + landing + ` refuses"]}`,
			ErrConsoleRouted, nil,
		},
		"a protected directory in the fix text": {
			`{"id":"x","kind":"bug","files":["docs/plans/p.md"],"fix":"rewrite go/internal/phases/ship/landing/ end to end"}`,
			ErrConsoleRouted, nil,
		},
		"a fix package absent at head": {
			`{"id":"x","kind":"bug","files":["docs/plans/p.md"],"fix":"rewrite go/internal/gaterun/"}`,
			ErrStaleFix, existingPaths("go", "go/internal", "docs"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			inbox := newInbox(t)
			path := filepath.Join(inbox, "2026-09-30T00-00-00Z-x.json")
			writeItem(t, path, tc.body)
			before, _ := os.ReadFile(path)

			_, err := New(inbox, &recordingAppender{}, WithProtectedPath(protected), WithPathExists(tc.exists)).RouteLane("x", "operator")

			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
			if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
				t.Errorf("a refused route rewrote the item:\n%s", after)
			}
		})
	}
}

func TestMover_RouteLane_AdmitsAFreshFixAndSkipsTheCheckWithoutASeam(t *testing.T) {
	t.Parallel()
	body := `{"id":"x","kind":"bug","files":["docs/plans/p.md"],"fix":"rewrite go/internal/gaterun/"}`
	for name, exists := range map[string]func(string) bool{
		"every path present": existingPaths("go", "go/internal", "go/internal/gaterun", "docs"),
		"no seam wired":      nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			inbox := newInbox(t)
			path := filepath.Join(inbox, "2026-09-30T00-00-00Z-x.json")
			writeItem(t, path, body)

			_, err := New(inbox, &recordingAppender{}, WithPathExists(exists)).RouteLane("x", "operator")

			if err != nil || readItem(t, path)["route"] != "lane" {
				t.Errorf("err = %v, item = %v, want a lane route", err, readItem(t, path))
			}
		})
	}
}
