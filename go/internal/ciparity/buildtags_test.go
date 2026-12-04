package ciparity

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBuildTagSets_DerivesMinimalSatisfyingCustomSets(t *testing.T) {
	t.Parallel()
	root := writeModule(t, map[string]string{
		"go.mod":                 "module m\n\ngo 1.23\n",
		"plain/a.go":             "package plain\n",
		"alpha/a_test.go":        "//go:build alpha\n\npackage alpha\n",
		"both/a_test.go":         "//go:build alpha && beta && !darwin\n\npackage both\n",
		"either/a_test.go":       "//go:build gamma || delta\n\npackage either\n",
		"neg/a_test.go":          "//go:build !epsilon\n\npackage neg\n",
		"plat/a_test.go":         "//go:build linux || darwin\n\npackage plat\n",
		"ignore/a_test.go":       "//go:build ignore\n\npackage ignore\n",
		"afterpkg/a_test.go":     "package afterpkg\n\n//go:build late\n",
		"testdata/skip_test.go":  "//go:build in_testdata\n\npackage skip\n",
		"vendor/v/skip_test.go":  "//go:build in_vendor\n\npackage v\n",
		".hidden/skip_test.go":   "//go:build in_hidden\n\npackage hidden\n",
		"_under/skip_test.go":    "//go:build in_under\n\npackage under\n",
		"nested/go.mod":          "module n\n\ngo 1.23\n",
		"nested/sub_test.go":     "//go:build in_submod\n\npackage nested\n",
		"release/a_test.go":      "//go:build go1.23 && !cgo\n\npackage release\n",
		"contradict/a_test.go":   "//go:build zeta && !zeta\n\npackage contradict\n",
		"subsumed/a_test.go":     "//go:build (alpha && beta) || alpha\n\npackage subsumed\n",
		"demorgan_and/a_test.go": "//go:build !(!theta || !iota)\n\npackage demorgan_and\n",
		"demorgan_or/a_test.go":  "//go:build !(!kappa && !lambda)\n\npackage demorgan_or\n",
		"not_ignore/a_test.go":   "//go:build !ignore\n\npackage not_ignore\n",
		"go1_only/a_test.go":     "//go:build go1\n\npackage go1_only\n",
	})

	got, err := BuildTagSets(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"alpha", "alpha,beta", "delta", "gamma", "iota,theta", "kappa", "lambda"}
	if !slices.Equal(got, want) {
		t.Fatalf("BuildTagSets = %v, want %v", got, want)
	}
}

func TestBuildTagSets_ReturnsErrorOnBadConstraintOrMissingDir(t *testing.T) {
	t.Parallel()
	if _, err := BuildTagSets(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing directory returned nil error")
	}
	bad := writeModule(t, map[string]string{
		"go.mod":    "module m\n\ngo 1.23\n",
		"a_test.go": "//go:build alpha && (\n\npackage a\n",
	})
	if _, err := BuildTagSets(bad); err == nil {
		t.Fatal("invalid //go:build constraint returned nil error")
	}
	unreadable := writeModule(t, map[string]string{"go.mod": "module m\n\ngo 1.23\n"})
	if err := os.Symlink(filepath.Join(unreadable, "missing.go"), filepath.Join(unreadable, "broken.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildTagSets(unreadable); err == nil {
		t.Fatal("unreadable go file returned nil error")
	}
}

func TestVetBuildTags_And_VetTagsMain(t *testing.T) {
	t.Parallel()
	goodMod := writeModule(t, map[string]string{
		"go.mod":                       "module m\n\ngo 1.23\n",
		"a.go":                         "package m\n",
		"a_test.go":                    "//go:build alpha\n\npackage m\nimport \"testing\"\nfunc TestA(t *testing.T) {}\n",
		"acs/cycle12/bad_test.go":      "//go:build acs\n\npackage cycle12\nfunc bad() { var x int = \"bad\"; _ = x }\n",
		"acs/cycle7x/ok_test.go":       "//go:build acs\n\npackage cycle7x\nimport \"testing\"\nfunc TestCycle7x(t *testing.T) {}\n",
		"acs/cycle/sub/ok_test.go":     "//go:build acs\n\npackage sub\nimport \"testing\"\nfunc TestSub(t *testing.T) {}\n",
		"acs/regression/ok/ok_test.go": "//go:build acs\n\npackage ok\nimport \"testing\"\nfunc TestOK(t *testing.T) {}\n",
	})

	var out, errOut bytes.Buffer
	if err := VetBuildTags(goodMod, &out, &errOut); err != nil {
		t.Fatalf("VetBuildTags on healthy module failed: %v\nstderr:\n%s", err, errOut.String())
	}
	if errOut.Len() != 0 {
		t.Errorf("healthy VetBuildTags wrote to stderr: %q", errOut.String())
	}

	out.Reset()
	errOut.Reset()
	if code := VetTagsMain([]string{"-dir", goodMod, "-list"}, &out, &errOut); code != 0 {
		t.Fatalf("VetTagsMain -list exit=%d, stderr=%s", code, errOut.String())
	}
	if got := strings.Fields(out.String()); !slices.Equal(got, []string{"acs", "alpha"}) {
		t.Errorf("VetTagsMain -list = %v, want [acs alpha]", got)
	}

	out.Reset()
	errOut.Reset()
	if code := VetTagsMain([]string{"-dir", goodMod}, &out, &errOut); code != 0 {
		t.Fatalf("VetTagsMain exit=%d, stderr=%s", code, errOut.String())
	}

	if err := os.WriteFile(filepath.Join(goodMod, "bad_test.go"), []byte("//go:build beta\n\npackage m\nfunc badBeta() { var n int = \"nope\"; _ = n }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	err := VetBuildTags(goodMod, &out, &errOut)
	var tagErr *TagVetError
	if !errors.As(err, &tagErr) {
		t.Fatalf("VetBuildTags error = %v, want *TagVetError", err)
	}
	if !slices.Equal(tagErr.Sets, []string{"beta"}) {
		t.Errorf("TagVetError.Sets = %v, want [beta]", tagErr.Sets)
	}
	if strings.Contains(errOut.String(), "-tags alpha") {
		t.Errorf("stderr blamed healthy set alpha:\n%s", errOut.String())
	}

	out.Reset()
	errOut.Reset()
	if code := VetTagsMain([]string{"-dir", goodMod}, &out, &errOut); code != 1 {
		t.Errorf("VetTagsMain on broken module = %d, want 1", code)
	}

	untagged := writeModule(t, map[string]string{"go.mod": "module m\n\ngo 1.23\n", "a.go": "package m\n"})
	for name, tc := range map[string]struct {
		args []string
		code int
	}{
		"untagged run":  {[]string{"-dir", untagged}, 1},
		"untagged list": {[]string{"-dir", untagged, "-list"}, 1},
		"bad dir list":  {[]string{"-dir", filepath.Join(t.TempDir(), "missing"), "-list"}, 1},
		"bad flag":      {[]string{"-nope"}, 2},
	} {
		out.Reset()
		errOut.Reset()
		if code := VetTagsMain(tc.args, &out, &errOut); code != tc.code {
			t.Errorf("%s: VetTagsMain = %d, want %d", name, code, tc.code)
		}
	}
}

func TestVetBuildTags_SkipsEmptyScopeAndReturnsScanError(t *testing.T) {
	t.Parallel()
	var out, errOut bytes.Buffer
	if err := VetBuildTags(filepath.Join(t.TempDir(), "missing"), &out, &errOut); err == nil {
		t.Fatal("VetBuildTags on missing dir returned nil error")
	}
	emptyScope := writeModule(t, map[string]string{
		"go.mod":             "module m\n\ngo 1.23\n",
		"impossible_test.go": "//go:build omega && linux && windows\n\npackage m\n",
	})
	if err := VetBuildTags(emptyScope, &out, &errOut); err != nil {
		t.Fatalf("VetBuildTags with empty package scope returned error: %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("VetBuildTags with empty package scope wrote stdout: %q", out.String())
	}
}
