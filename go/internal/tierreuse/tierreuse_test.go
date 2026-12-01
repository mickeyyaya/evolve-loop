package tierreuse

import (
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func resultsEqual(a, b []Result) bool {
	return slices.EqualFunc(a, b, func(x, y Result) bool {
		return x.Package == y.Package && x.Passed == y.Passed && slices.Equal(x.Tags, y.Tags) && slices.Equal(x.Flags, y.Flags)
	})
}

func TestTap_ReadsOnlyThePackageLevelResults(t *testing.T) {
	t.Parallel()
	tap := NewTap([]string{"test", "-json", "-count=1", "-timeout", "5m", "-tags", "integration,acs", "./a", "./b"})
	stream := `{"Action":"run","Package":"p/a","Test":"TestX"}
{"Action":"pass","Package":"p/a","Test":"TestX"}
{"Action":"skip","Package":"p/none"}
not json at all
{"Action":"output","Package":"p/a","Output":"ok\n"}
{"Action":"pass","Package":"p/a"}
{"Action":"fail","Package":"p/b","FailedBuild":"p/b"}
{"Action":"pass"}
`
	for _, chunk := range []string{stream[:37], stream[37:120], stream[120:]} {
		if n, err := io.WriteString(tap, chunk); n != len(chunk) || err != nil {
			t.Fatalf("write = %d, %v", n, err)
		}
	}
	want := []Result{
		{Package: "p/a", Passed: true, Tags: []string{"integration", "acs"}, Flags: []string{"-json", "-count=1", "-timeout", "5m"}},
		{Package: "p/b", Tags: []string{"integration", "acs"}, Flags: []string{"-json", "-count=1", "-timeout", "5m"}},
	}
	if got := tap.Results(); len(got) != 2 || !resultsEqual(got, want) {
		t.Fatalf("a result per package-level pass or fail, across split writes; got %+v", got)
	}
}

func TestTap_ALineWithoutANewlinePastTheCapIsDroppedAndCounted(t *testing.T) {
	t.Parallel()
	tap := NewTap([]string{"test"})
	huge := strings.Repeat("x", maxTapLine+1)
	if _, err := io.WriteString(tap, huge); err != nil {
		t.Fatal(err)
	}
	if tap.Dropped() != 1 || len(tap.partial) != 0 {
		t.Fatalf("the buffer is dropped and counted; dropped=%d held=%d", tap.Dropped(), len(tap.partial))
	}
	if _, err := io.WriteString(tap, "tail of the dropped line\n{\"Action\":\"pass\",\"Package\":\"p/a\"}\n"); err != nil {
		t.Fatal(err)
	}
	if got := tap.Results(); len(got) != 1 || got[0].Package != "p/a" {
		t.Fatalf("the stream recovers at the next line; got %+v", got)
	}
	small := NewTap([]string{"test"})
	if _, err := io.WriteString(small, strings.Repeat("x", 1000)); err != nil || small.Dropped() != 0 || len(small.partial) != 1000 {
		t.Fatalf("a short partial line is kept; dropped=%d held=%d", small.Dropped(), len(small.partial))
	}
}

func TestTap_WriteReportsTheWholeChunkAndKeepsAnUnfinishedLine(t *testing.T) {
	t.Parallel()
	var tap *Tap = NewTap([]string{"test"})
	chunk := []byte(`{"Action":"pass","Package":"p/a"}`)
	n, err := tap.Write(chunk)
	if n != len(chunk) || err != nil {
		t.Fatalf("Write = %d, %v; want %d, nil", n, err, len(chunk))
	}
	if len(tap.Results()) != 0 {
		t.Fatalf("a line with no newline is not read yet; got %+v", tap.Results())
	}
	if _, err := tap.Write([]byte("\n")); err != nil || len(tap.Results()) != 1 {
		t.Fatalf("the newline completes the line; got %+v err=%v", tap.Results(), err)
	}
}

func TestSplitTestArgs_SeparatesFlagsTagsAndPackages(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		args  []string
		flags []string
		tags  []string
	}{
		{"pack", []string{"test", "-json", "-count=1", "-timeout", "20m", "./a/...", "./b"}, []string{"-json", "-count=1", "-timeout", "20m"}, nil},
		{"tagged", []string{"test", "-json", "-count=1", "-timeout", "20m", "-tags", "integration,acs", "./a"}, []string{"-json", "-count=1", "-timeout", "20m"}, []string{"integration", "acs"}},
		{"by name", []string{"test", "-json", "-run", "^(X)$", "./a"}, []string{"-json", "-run", "^(X)$"}, nil},
		{"dangling valued flags", []string{"test", "-run"}, []string{"-run"}, nil},
		{"dangling tags", []string{"test", "-tags"}, []string{"-tags"}, nil},
	}
	for _, c := range cases {
		flags, tags := SplitTestArgs(c.args)
		if !slices.Equal(flags, c.flags) || !slices.Equal(tags, c.tags) {
			t.Errorf("%s: flags %q tags %q; want flags %q tags %q", c.name, flags, tags, c.flags, c.tags)
		}
	}
}

func TestSplitPackages_KeepsValuedFlagsAndSeparatesPatterns(t *testing.T) {
	t.Parallel()
	flagArgs, patterns := SplitPackages([]string{"test", "-p", "4", "-parallel", "4", "-tags", "x", "-timeout", "20m", "-json", "./a/...", "./b"})
	if want := []string{"test", "-p", "4", "-parallel", "4", "-tags", "x", "-timeout", "20m", "-json"}; !slices.Equal(flagArgs, want) {
		t.Fatalf("flagArgs = %q, want %q", flagArgs, want)
	}
	if want := []string{"./a/...", "./b"}; !slices.Equal(patterns, want) {
		t.Fatalf("patterns = %q, want %q", patterns, want)
	}
}

func TestCIEnvAllowlist_NamesTheTwelveVariablesOfTheCITier(t *testing.T) {
	t.Parallel()
	want := "PATH HOME TMPDIR USER SHELL GOROOT GOPATH GOCACHE GOMODCACHE GOFLAGS GOTOOLCHAIN CC"
	if got := strings.Join(CIEnvAllowlist, " "); got != want {
		t.Fatalf("allowlist = %q, want %q", got, want)
	}
}

func TestTierreuse_ImportsNoModuleLocalPackage(t *testing.T) {
	t.Parallel()
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	for _, dep := range strings.Fields(string(out)) {
		if strings.HasPrefix(dep, "github.com/mickeyyaya/evolve-loop/") && !strings.HasSuffix(dep, "/internal/tierreuse") {
			t.Errorf("the leaf decider may import only the standard library; it reaches %s", dep)
		}
	}
}
