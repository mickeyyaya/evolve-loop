//go:build acs

package cycle2768

import (
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var (
	buildOnce sync.Once
	buildDir  string
	builtPath string
	buildErr  error
)

func TestMain(m *testing.M) {
	code := m.Run()
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
	os.Exit(code)
}

func vettagsBinary(t *testing.T) string {
	t.Helper()
	dir := acsassert.GoModuleDir(t)
	buildOnce.Do(func() {
		buildDir, buildErr = os.MkdirTemp("", "cycle2768-vettags-")
		if buildErr != nil {
			return
		}
		builtPath = filepath.Join(buildDir, "vettags")
		_, stderr, _, err := acsassert.SubprocessOutputIn(dir, "go", "build", "-o", builtPath, "./cmd/vettags")
		if err != nil {
			buildErr = err
			t.Logf("go build output tail: %s", acsassert.OutputTail(stderr, 30))
		}
	})
	if buildErr != nil {
		t.Fatalf("cannot build the production vettags command: %v", buildErr)
	}
	return builtPath
}

func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	files["go.mod"] = "module fixture\n\ngo 1.23\n"
	for rel, body := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const (
	goodTaggedTest   = "package fixture\n\nimport \"testing\"\n\nfunc TestGood(t *testing.T) {}\n"
	brokenTaggedTest = "package fixture\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) { var n int = \"text\"; _ = n }\n"
	plainFile        = "package fixture\n"
)

func gated(constraint, body string) string {
	return "//go:build " + constraint + "\n\n" + body
}

func TestC2768_001_SpikeTaggedCommandPackageVetsClean(t *testing.T) {
	_, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "vet", "-tags", "spike", "./cmd/evolve/")
	if err != nil || code != 0 {
		t.Fatalf("go vet -tags spike ./cmd/evolve/ exit=%d err=%v\n%s", code, err, acsassert.OutputTail(stderr, 20))
	}
}

func TestC2768_002_TagSetsOfTheRealTreeAreDerivedFromItsSourceFiles(t *testing.T) {
	sets, err := ciparity.BuildTagSets(acsassert.GoModuleDir(t))
	if err != nil {
		t.Fatalf("BuildTagSets over the real module: %v", err)
	}
	for _, want := range []string{"acs", "e2e", "e2e,evolve_test_phases", "evolve_test_phases", "integration", "notmux", "spike"} {
		if !slices.Contains(sets, want) {
			t.Errorf("derived sets %v lack %q, a set that the tree's //go:build lines use", sets, want)
		}
	}
	platform := []string{"darwin", "linux", "windows", "unix", "amd64", "arm64", "cgo", "ignore"}
	for _, set := range sets {
		for _, tag := range strings.Split(set, ",") {
			if slices.Contains(platform, tag) {
				t.Errorf("derived set %q holds platform or sentinel tag %q, which no -tags flag needs", set, tag)
			}
		}
	}
	if !slices.IsSorted(sets) || len(slices.Compact(slices.Clone(sets))) != len(sets) {
		t.Errorf("derived sets %v are not sorted and unique", sets)
	}
}

func TestC2768_003_ConstraintExpressionsYieldTheirMinimalSatisfyingTagSets(t *testing.T) {
	cases := []struct {
		name       string
		constraint string
		want       []string
	}{
		{"single custom tag", "alpha", []string{"alpha"}},
		{"negated custom tag needs no flag", "!alpha", nil},
		{"conjunction with negation", "alpha && !beta", []string{"alpha"}},
		{"conjunction of two tags needs both", "alpha && beta", []string{"alpha,beta"}},
		{"disjunction yields each alternative", "alpha || beta", []string{"alpha", "beta"}},
		{"platform atoms are free", "alpha && (darwin || linux)", []string{"alpha"}},
		{"negated platform atom is free", "alpha && !darwin", []string{"alpha"}},
		{"unix with custom tag", "unix && alpha", []string{"alpha"}},
		{"platform only", "darwin || linux", nil},
		{"negated platform only", "!windows", nil},
		{"ignore sentinel", "ignore", nil},
		{"release tag", "go1.21", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := writeModule(t, map[string]string{
				"pkg/a_test.go": gated(tc.constraint, goodTaggedTest),
				"pkg/a.go":      plainFile,
			})
			got, err := ciparity.BuildTagSets(root)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("//go:build %s gave %v, want %v", tc.constraint, got, tc.want)
			}
		})
	}
}

func TestC2768_004_OnlyRealConstraintLinesInRealPackageFilesCount(t *testing.T) {
	root := writeModule(t, map[string]string{
		"headed/a_test.go":      "// Copyright header\n\n//go:build headed\n\npackage headed\n",
		"rawstring/a_test.go":   "package rawstring\n\nvar s = `\n//go:build fake\n`\n",
		"afterpkg/a_test.go":    "package afterpkg\n\n//go:build lateline\n",
		"testdata/a_test.go":    gated("intestdata", goodTaggedTest),
		"vendor/v/a_test.go":    gated("invendor", goodTaggedTest),
		".hidden/a_test.go":     gated("inhidden", goodTaggedTest),
		"_skipped/a_test.go":    gated("inunderscore", goodTaggedTest),
		"nontest/a.go":          gated("onproduction", plainFile),
		"nogo/README.md":        "//go:build inreadme\n",
		"nested/deep/b_test.go": gated("deep", goodTaggedTest),
	})
	got, err := ciparity.BuildTagSets(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"deep", "headed", "onproduction"}
	if !slices.Equal(got, want) {
		t.Errorf("derived sets = %v, want %v", got, want)
	}
}

func TestC2768_005_ANewTagInASourceFileAppearsWithoutAnyListEdit(t *testing.T) {
	files := map[string]string{"pkg/a_test.go": gated("alpha", goodTaggedTest)}
	before, err := ciparity.BuildTagSets(writeModule(t, files))
	if err != nil {
		t.Fatal(err)
	}
	files["pkg/novel_test.go"] = gated("zz_never_seen_before_tag", goodTaggedTest)
	after, err := ciparity.BuildTagSets(writeModule(t, files))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(before, []string{"alpha"}) || !slices.Equal(after, []string{"alpha", "zz_never_seen_before_tag"}) {
		t.Errorf("before = %v, after = %v; the added file's tag must be the only difference", before, after)
	}
}

func TestC2768_006_CommandListsTheDerivedSetsAndRefusesAnEmptyTree(t *testing.T) {
	bin := vettagsBinary(t)
	root := writeModule(t, map[string]string{
		"a_test.go": gated("alpha && beta", goodTaggedTest),
		"b_test.go": gated("gamma", goodTaggedTest),
	})
	stdout, stderr, code, err := acsassert.SubprocessOutput(bin, "-dir", root, "-list")
	if err != nil || code != 0 {
		t.Fatalf("vettags -list exit=%d err=%v\n%s", code, err, stderr)
	}
	if got, want := strings.Fields(stdout), []string{"alpha,beta", "gamma"}; !slices.Equal(got, want) {
		t.Errorf("vettags -list printed %v, want %v", got, want)
	}
	untagged := writeModule(t, map[string]string{"a.go": plainFile, "a_test.go": gated("darwin || linux", goodTaggedTest)})
	if _, _, code, _ := acsassert.SubprocessOutput(bin, "-dir", untagged); code != 1 {
		t.Errorf("vettags over a tree with no custom tag exit=%d, want 1 so that a mis-pointed -dir is never a silent green", code)
	}
	if _, _, code, _ := acsassert.SubprocessOutput(bin, "-no-such-flag"); code != 2 {
		t.Errorf("vettags with an unknown flag exit=%d, want 2", code)
	}
}

func TestC2768_007_ABrokenTagGatedFileFailsTheStepWhilePlainVetStaysGreen(t *testing.T) {
	bin := vettagsBinary(t)
	healthy := map[string]string{
		"a.go":      plainFile,
		"a_test.go": gated("gated", goodTaggedTest),
	}
	healthyRoot := writeModule(t, healthy)
	if _, stderr, code, err := acsassert.SubprocessOutputIn(healthyRoot, "go", "vet", "./..."); err != nil || code != 0 {
		t.Fatalf("precondition: plain go vet of the healthy fixture exit=%d: %s", code, stderr)
	}
	if _, stderr, code, err := acsassert.SubprocessOutput(bin, "-dir", healthyRoot); err != nil || code != 0 {
		t.Fatalf("vettags over a healthy tagged tree exit=%d err=%v\n%s", code, err, stderr)
	}

	healthy["b_test.go"] = gated("brokentag", brokenTaggedTest)
	brokenRoot := writeModule(t, healthy)
	if _, stderr, code, err := acsassert.SubprocessOutputIn(brokenRoot, "go", "vet", "./..."); err != nil || code != 0 {
		t.Fatalf("precondition: plain go vet must not see the tag-gated file, exit=%d: %s", code, stderr)
	}
	_, stderr, code, _ := acsassert.SubprocessOutput(bin, "-dir", brokenRoot)
	if code != 1 {
		t.Fatalf("vettags over a tree with a broken tag-gated file exit=%d, want 1\n%s", code, stderr)
	}
	if !strings.Contains(stderr, "brokentag") {
		t.Errorf("stderr does not name the failing set brokentag:\n%s", stderr)
	}
	if strings.Contains(stderr, "-tags gated") {
		t.Errorf("stderr blames the healthy set gated:\n%s", stderr)
	}
}

func TestC2768_008_AFileNeedingTwoTagsTogetherIsVettedUnderBoth(t *testing.T) {
	root := writeModule(t, map[string]string{
		"a.go":          plainFile,
		"alpha_test.go": gated("alpha", goodTaggedTest),
		"beta_test.go":  gated("beta", strings.Replace(goodTaggedTest, "TestGood", "TestGoodBeta", 1)),
		"both_test.go":  gated("alpha && beta", brokenTaggedTest),
	})
	var failure *ciparity.TagVetError
	err := ciparity.VetBuildTags(root, io.Discard, io.Discard)
	if !errors.As(err, &failure) {
		t.Fatalf("VetBuildTags error = %v, want a *ciparity.TagVetError", err)
	}
	if want := []string{"alpha,beta"}; !slices.Equal(failure.Sets, want) {
		t.Errorf("failing sets = %v, want %v: each single tag vets clean and only the pair breaks", failure.Sets, want)
	}
}

type workflowFile struct {
	Jobs map[string]struct {
		Steps []struct {
			Name            string `yaml:"name"`
			Run             string `yaml:"run"`
			If              string `yaml:"if"`
			ContinueOnError string `yaml:"continue-on-error"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// acs-predicate: config-check
func TestC2768_009_TheLintJobRunsTheTagVetCommandAsAHardFailStep(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), ".github", "workflows", "go.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var wf workflowFile
	if err := yaml.Unmarshal(raw, &wf); err != nil {
		t.Fatal(err)
	}
	lint, ok := wf.Jobs["lint"]
	if !ok {
		t.Fatal("go.yml has no lint job")
	}
	for _, step := range lint.Steps {
		if !strings.Contains(step.Run, "cmd/vettags") {
			continue
		}
		if step.If != "" || step.ContinueOnError != "" {
			t.Errorf("step %q has if=%q continue-on-error=%q; the tag vet must hard-fail", step.Name, step.If, step.ContinueOnError)
		}
		return
	}
	t.Error("the lint job of go.yml has no step that runs ./cmd/vettags")
}

func TestC2768_010_PointInTimeCyclePredicatesAreOutsideTheAcsVetScope(t *testing.T) {
	healthy := map[string]string{
		"a.go":                          plainFile,
		"acs/cycle7/a_test.go":          gated("acs", brokenTaggedTest),
		"acs/regression/c7/a_test.go":   gated("acs", goodTaggedTest),
		"internal/x/a_test.go":          gated("acs", goodTaggedTest),
		"acs/redteam/a_test.go":         gated("acs", goodTaggedTest),
		"acs/cycle12345/other_test.go":  gated("acs", brokenTaggedTest),
		"internal/acs/cycle9/c_test.go": gated("acs", goodTaggedTest),
	}
	if err := ciparity.VetBuildTags(writeModule(t, healthy), io.Discard, io.Discard); err != nil {
		t.Errorf("a broken acs/cycle<N> package is point-in-time and outside the gate scope, yet VetBuildTags failed: %v", err)
	}
	for name, broken := range map[string]string{
		"acs/regression/c8/b_test.go": "regression predicate",
		"acs/redteam/b_test.go":       "red-team predicate",
		"internal/y/b_test.go":        "ordinary package",
		"acs/cycle7x/b_test.go":       "directory that only starts like a cycle",
	} {
		files := maps.Clone(healthy)
		files[name] = gated("acs", brokenTaggedTest)
		var failure *ciparity.TagVetError
		err := ciparity.VetBuildTags(writeModule(t, files), io.Discard, io.Discard)
		if !errors.As(err, &failure) || !slices.Equal(failure.Sets, []string{"acs"}) {
			t.Errorf("a broken %s at %s: VetBuildTags error = %v, want a TagVetError on set acs", broken, name, err)
		}
	}
}
