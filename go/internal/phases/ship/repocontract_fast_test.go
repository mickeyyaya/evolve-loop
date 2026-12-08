package ship

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/repocontract"
)

func changedInputs() map[string][]string {
	return map[string][]string{
		"unknown":    repocontract.UnknownChange(),
		"goOnly":     {"go/internal/guards/x.go"},
		"nonGoFiles": {"docs/a.md", ".github/workflows/required.yml"},
	}
}

func selectionKeys(selections []repocontract.TestSelection) []string {
	var keys []string
	for _, s := range selections {
		for _, test := range s.Tests {
			keys = append(keys, s.Package+"."+test)
		}
	}
	slices.Sort(keys)
	return keys
}

func TestFastAndHeavySelections_PartitionTheWholeSelectionForEveryChange(t *testing.T) {
	t.Parallel()
	for name, changed := range changedInputs() {
		fast, heavy := FastSelections(changed), HeavySelections(changed)
		whole := selectionKeys(repoContractSelectionsFor(changed))
		union := selectionKeys(append(slices.Clone(fast), heavy...))
		if !slices.Equal(union, whole) {
			t.Errorf("%s: fast+heavy differ from the whole selection (%d vs %d)", name, len(union), len(whole))
		}
		fastKeys := map[string]bool{}
		for _, k := range selectionKeys(fast) {
			fastKeys[k] = true
		}
		for _, k := range selectionKeys(heavy) {
			if fastKeys[k] {
				t.Errorf("%s: %s is in both parts", name, k)
			}
		}
		for _, s := range heavy {
			if !repocontract.HeavyPackage(s.Package) {
				t.Errorf("%s: heavy part holds %s", name, s.Package)
			}
		}
		for _, s := range fast {
			if repocontract.HeavyPackage(s.Package) {
				t.Errorf("%s: fast part holds %s", name, s.Package)
			}
		}
		if len(fast) == 0 || len(heavy) == 0 {
			t.Errorf("%s: both parts hold a selection: fast=%d heavy=%d", name, len(fast), len(heavy))
		}
	}
}

func TestFastSelections_KeepTheDataFileRowsAndDropTheNonTreeTestsOfAnEnvExclusivePackage(t *testing.T) {
	t.Parallel()
	changed := changedInputs()["nonGoFiles"]
	fast := FastSelections(changed)
	keys := selectionKeys(fast)
	if !slices.Contains(keys, "./internal/ciparity."+requiredWorkflowTest) {
		t.Errorf("the fast part keeps the data-file row of ./internal/ciparity")
	}
	tree := map[string][]string{}
	for _, s := range repocontract.TreeReadingTests() {
		tree[s.Package] = append(tree[s.Package], s.Tests...)
	}
	for _, s := range fast {
		if !ciparity.EnvExclusivePkg(s.Package) {
			continue
		}
		for _, test := range s.Tests {
			if !slices.Contains(tree[s.Package], test) {
				t.Errorf("env-exclusive %s keeps the non-tree test %s", s.Package, test)
			}
		}
	}
}

func TestPackSelectionDigest_IsStableAndFollowsTheSelection(t *testing.T) {
	t.Parallel()
	a := PackSelectionDigest(changedInputs()["goOnly"])
	if a == "" || a != PackSelectionDigest(changedInputs()["goOnly"]) {
		t.Fatalf("the digest is non-empty and stable: %q", a)
	}
	if a == PackSelectionDigest(changedInputs()["nonGoFiles"]) {
		t.Errorf("a different selection gives a different digest")
	}
	if PackSelectionDigest(changedInputs()["unknown"]) != PackSelectionDigest(changedInputs()["nonGoFiles"]) {
		t.Errorf("two change lists that give one selection give one digest")
	}
}

func TestRunRepoContractFastPack_RunsThePatternsAndOnlyTheFastSelection(t *testing.T) {
	calls := recordGoTestJSON(t)
	changed := changedInputs()["unknown"]
	reds, diagnostic, err := RunRepoContractFastPack(context.Background(), "", t.TempDir(), changed)
	if reds != nil || diagnostic != "" || err != nil {
		t.Fatalf("a green fast pack returns nothing: %v %q %v", reds, diagnostic, err)
	}
	if len(*calls) != 2 {
		t.Fatalf("one call for the patterns and one by-name call: %d", len(*calls))
	}
	args := byNameCall(t, *calls)
	for _, pkg := range []string{"./cmd/evolve", "./internal/bridge", "./internal/core"} {
		if slices.Contains(args, pkg) {
			t.Errorf("the fast call names the heavy package %s", pkg)
		}
	}
	if !strings.Contains(strings.Join(args, " "), requiredWorkflowTest) {
		t.Errorf("the fast call keeps the data-file row")
	}
	for _, pattern := range repocontract.Packages() {
		if !slices.Contains((*calls)[0], pattern) {
			t.Errorf("the first call runs the pattern %s", pattern)
		}
	}
}

func TestRunRepoContractFastPack_ARedNamesTheTest(t *testing.T) {
	prev := goTestJSONFn
	goTestJSONFn = func(_ context.Context, _ string, _ packLog, args []string) packOutcome {
		if slices.Contains(args, "-run") {
			return redPack("internal/guards.TestRed")
		}
		return greenPack()
	}
	t.Cleanup(func() { goTestJSONFn = prev })
	reds, _, err := RunRepoContractFastPack(context.Background(), "", t.TempDir(), repocontract.UnknownChange())
	if err == nil || !slices.Contains(reds, "internal/guards.TestRed") {
		t.Fatalf("a red is named: reds=%v err=%v", reds, err)
	}
}

func TestPackSelectionDigest_FollowsThePackagePatterns(t *testing.T) {
	changed := changedInputs()["goOnly"]
	before := PackSelectionDigest(changed)
	prev := repoContractPackages
	repoContractPackages = append(slices.Clone(prev), "./internal/extra/...")
	defer func() { repoContractPackages = prev }()
	if PackSelectionDigest(changed) == before {
		t.Fatal("a new whole-package pattern must change the digest")
	}
}
