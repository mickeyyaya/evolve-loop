package inboxbatch_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
)

func existsIn(present ...string) func(string) bool {
	return func(p string) bool { return slices.Contains(present, strings.TrimSuffix(p, "/")) }
}

func TestStaleFixPaths_NamesPathsAbsentAtHead(t *testing.T) {
	t.Parallel()
	exists := existsIn("go", "go/internal", "go/internal/real", "docs")
	for name, tc := range map[string]struct {
		fix  string
		want []string
	}{
		"a missing package directory":      {"edit go/internal/gaterun/ and go/internal/real/", []string{"go/internal/gaterun/"}},
		"a missing file in a missing dir":  {"change go/internal/gone/x.go", []string{"go/internal/gone/x.go"}},
		"a new file in an existing dir":    {"add go/internal/real/new.go", nil},
		"prose that is not a repo path":    {"retry and/or abort, see origin/main", nil},
		"a trailing full stop":             {"see docs/missing/dir.", []string{"docs/missing/dir"}},
		"each missing path once":           {"go/internal/a/ then go/internal/a/ again", []string{"go/internal/a/"}},
		"empty fix text":                   {"", nil},
		"a present directory with a slash": {"go/internal/real/", nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			surface := decode(t, `{"id":"a","fix":"`+tc.fix+`"}`).FixSurface()
			if got := inboxbatch.StaleFixPaths(surface, exists); !slices.Equal(got, tc.want) {
				t.Errorf("StaleFixPaths(%q) = %v, want %v", tc.fix, got, tc.want)
			}
		})
	}
}

func TestItem_FixText_ReadsOnlyAStringFix(t *testing.T) {
	t.Parallel()
	if got := decode(t, `{"id":"a","fix":"  edit it "}`).FixText(); got != "edit it" {
		t.Errorf("FixText = %q", got)
	}
	if got := decode(t, `{"id":"a","fix":["x"]}`).FixText(); got != "" {
		t.Errorf("FixText of a non-string fix = %q, want empty", got)
	}
}

func TestItem_ProtectedReach_ReadsTextEvenWhenFilesAreDeclared(t *testing.T) {
	t.Parallel()
	protected := func(p string) bool { return p == "go/internal/phases/ship/landing/intent.go" }
	it := decode(t, `{"id":"a","files":["docs/plans/x.md"],"fix":"change go/internal/phases/ship/landing/intent.go"}`)
	if got := it.ProtectedReach(protected, nil); got != "go/internal/phases/ship/landing/intent.go" {
		t.Errorf("ProtectedReach = %q", got)
	}
}

func TestFirstProtected_ReturnsTheFirstProtectedPathAndEmptyWithoutAJudge(t *testing.T) {
	t.Parallel()
	protected := func(p string) bool { return strings.HasPrefix(p, "go/internal/guards/") }
	paths := []string{"docs/a.md", "go/internal/guards/b.go", "go/internal/guards/c.go"}
	if got := inboxbatch.FirstProtected(paths, protected); got != "go/internal/guards/b.go" {
		t.Errorf("FirstProtected = %q, want the first protected path", got)
	}
	if got := inboxbatch.FirstProtected(paths[:1], protected); got != "" {
		t.Errorf("FirstProtected over unprotected paths = %q, want empty", got)
	}
	if got := inboxbatch.FirstProtected(paths, nil); got != "" {
		t.Errorf("nil judge = %q, want empty", got)
	}
}

func TestItem_FixSurface_ListsFilesAndDirectoriesOfTheFixAndTheAcceptanceOnce(t *testing.T) {
	t.Parallel()
	it := decode(t, `{"id":"a","fix":"rewrite go/internal/guards/ and docs/a.md, see docs/a.md.","acceptance":["go/internal/guards/ref.go refuses","retry and/or abort"],"summary":"never read go/internal/hidden/"}`)

	got := it.FixSurface()

	want := []string{"go/internal/guards/", "docs/a.md", "go/internal/guards/ref.go", "and/or"}
	if !slices.Equal(got, want) {
		t.Errorf("FixSurface = %v, want %v", got, want)
	}
}

func TestItem_ProtectedReach_JudgesTextDirectoriesAndTheExtraSurface(t *testing.T) {
	t.Parallel()
	protected := func(p string) bool { return strings.HasPrefix(p, "go/internal/guards") }
	for name, tc := range map[string]struct {
		record string
		extra  []string
		want   string
	}{
		"a directory in the fix":        {`{"id":"a","fix":"rewrite go/internal/guards/ end to end"}`, nil, "go/internal/guards/"},
		"a directory in the acceptance": {`{"id":"a","acceptance":["go/internal/guards covers it"]}`, nil, "go/internal/guards"},
		"a file in the summary":         {`{"id":"a","summary":"touch go/internal/guards/a.go"}`, nil, "go/internal/guards/a.go"},
		"an extra path":                 {`{"id":"a","fix":"edit docs/a.md"}`, []string{"go/internal/guards/x.go"}, "go/internal/guards/x.go"},
		"nothing protected":             {`{"id":"a","fix":"edit docs/a.md"}`, nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := decode(t, tc.record).ProtectedReach(protected, tc.extra); got != tc.want {
				t.Errorf("ProtectedReach = %q, want %q", got, tc.want)
			}
		})
	}
	if got := decode(t, `{"id":"a","fix":"go/internal/guards/"}`).ProtectedReach(nil, nil); got != "" {
		t.Errorf("nil judge = %q, want empty", got)
	}
}
