package core

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	namedTest      = "package q\n\nimport \"testing\"\n\nfunc TestQ(t *testing.T) {}\n"
	unnamedExport  = "package q\n\nfunc Unnamed() int { return 1 }\n"
	enforceList    = "./q\n"
	singleRunCut   = "enforce"
	singleRunWatch = "shadow"
)

func twoPackages(single string) floorSpec {
	return floorSpec{
		policy:  singleRunPolicy("shadow", single),
		base:    map[string]string{"go/.apicover-enforce": enforceList},
		changed: map[string]string{"go/p/p.go": pinSource, "go/q/q.go": unnamedExport, "go/q/q_test.go": namedTest},
	}
}

func TestSuiteBuildFloorChecks_RunsEachChangedPackageOnceInAGreenPass(t *testing.T) {
	in, runs, _ := newFloorRuns(t, twoPackages(singleRunCut))

	out := SuiteBuildFloorChecks(context.Background(), in)

	for _, pkg := range []string{"./p", "./q"} {
		if got := runs.runsOf(pkg); got != 1 {
			t.Errorf("%s ran %d go test times in a green pass at enforce, want 1; cover %v plain %v", pkg, got, runs.cover, runs.plain)
		}
	}
	if !strings.Contains(strings.Join(out, "\n"), "apicover naming floor") {
		t.Errorf("the naming check reads the cover profile and still names the unnamed export of ./q; got %v", out)
	}
}

func TestSuiteBuildFloorChecks_AtShadowEachChangedPackageStillRunsTwice(t *testing.T) {
	for _, single := range []string{"", singleRunWatch, "off"} {
		in, runs, _ := newFloorRuns(t, twoPackages(single))

		SuiteBuildFloorChecks(context.Background(), in)

		for _, pkg := range []string{"./p", "./q"} {
			if got := runs.runsOf(pkg); got != 2 {
				t.Errorf("single_run %q: %s ran %d times, want the unchanged 2; cover %v plain %v", single, pkg, got, runs.cover, runs.plain)
			}
		}
	}
}

func lockTurns(c *signalcenter.Center) int {
	n := 0
	for _, e := range c.Recent() {
		if e.Code == signalcenter.CodeHostVerifyLockWait && e.Fields["source"] == "build-floor" {
			n++
		}
	}
	return n
}

func TestSuiteBuildFloorChecks_TakesOneLockTurnInAGreenPass(t *testing.T) {
	in, _, signals := newFloorRuns(t, twoPackages(singleRunCut))

	SuiteBuildFloorChecks(context.Background(), in)

	if got := lockTurns(signals); got != 1 {
		t.Errorf("lock turns = %d, want 1 for a green pass that changes an enforced package", got)
	}
}

func TestSuiteBuildFloorChecks_AtShadowAGreenPassStillTakesTwoLockTurns(t *testing.T) {
	in, _, signals := newFloorRuns(t, twoPackages(singleRunWatch))

	SuiteBuildFloorChecks(context.Background(), in)

	if got := lockTurns(signals); got != 2 {
		t.Errorf("lock turns = %d, want the unchanged 2 at shadow", got)
	}
}

func TestSuiteBuildFloorChecks_TheCoverProfileIsGoneOnceTheNamingCheckRead(t *testing.T) {
	in, runs, _ := newFloorRuns(t, twoPackages(singleRunCut))

	SuiteBuildFloorChecks(context.Background(), in)

	if len(runs.profiles) != 1 {
		t.Fatalf("profiles = %v, want the one profile of the one cover run", runs.profiles)
	}
	if _, err := os.Stat(filepath.Dir(runs.profiles[0])); !os.IsNotExist(err) {
		t.Errorf("the temp dir of the cover profile outlives the floor pass: %v", err)
	}
}

func TestSuiteBuildFloorChecks_AtShadowEachCoveredPackageRecordsItsTwoVerdicts(t *testing.T) {
	spec := twoPackages(singleRunWatch)
	spec.plainRed = map[string]int{"./p": 9}
	in, _, signals := newFloorRuns(t, spec)

	out := strings.Join(SuiteBuildFloorChecks(context.Background(), in), "\n")

	got := map[string]map[string]string{}
	for _, e := range signals.Recent() {
		if e.Code == CodeCoverSingleRunShadow {
			got[e.Fields["package"]] = e.Fields
		}
	}
	if len(got) != 2 || got["./p"]["cover"] != "green" || got["./p"]["plain"] != "red" || got["./p"]["disagree"] != "true" || got["./q"]["plain"] != "green" {
		t.Errorf("shadow records = %v, want ./p with cover green, plain red and a disagreement, and ./q with two green verdicts", got)
	}
	if !strings.Contains(out, "./p: unit tests FAIL") {
		t.Errorf("at shadow the plain run still judges; got %q", out)
	}
}

func TestSuiteBuildFloorChecks_AtShadowAnAgreeingPackageRecordsNoDisagreement(t *testing.T) {
	in, _, signals := newFloorRuns(t, twoPackages(singleRunWatch))

	SuiteBuildFloorChecks(context.Background(), in)

	for _, e := range signals.Recent() {
		if e.Code == CodeCoverSingleRunShadow && (e.Fields["cover"] != "green" || e.Fields["plain"] != "green" || e.Fields["disagree"] != "false" || e.Fields["would_skip_plain"] != "true") {
			t.Errorf("record %v, want two green verdicts, no disagreement and would_skip_plain", e.Fields)
		}
	}
}

func TestSuiteBuildFloorChecks_AtOffTheShadowRecordIsNotWritten(t *testing.T) {
	in, _, signals := newFloorRuns(t, twoPackages("off"))

	SuiteBuildFloorChecks(context.Background(), in)

	for _, e := range signals.Recent() {
		if e.Code == CodeCoverSingleRunShadow {
			t.Errorf("single_run off wrote a shadow record: %v", e.Fields)
		}
	}
}

func TestSuiteBuildFloorChecks_AtEnforceTheShadowRecordIsNotWritten(t *testing.T) {
	cases := map[string]floorSpec{
		"a green pass":     twoPackages(singleRunCut),
		"a plumbing fault": func() floorSpec { s := twoPackages(singleRunCut); s.coverPlumbing = true; return s }(),
	}
	for name, spec := range cases {
		in, runs, signals := newFloorRuns(t, spec)

		SuiteBuildFloorChecks(context.Background(), in)

		if name == "a green pass" && runs.plainCount("./p") != 0 {
			t.Errorf("%s: the cut did not act, plain runs of ./p = %d", name, runs.plainCount("./p"))
		}
		for _, e := range signals.Recent() {
			if e.Code == CodeCoverSingleRunShadow {
				t.Errorf("%s: enforce wrote a shadow record for a plain run it cut: %v", name, e.Fields)
			}
		}
	}
}

func TestSuiteBuildFloorChecks_AtEnforceAPackageOutsideTheCoverSetKeepsItsPlainRun(t *testing.T) {
	in, runs, _ := newFloorRuns(t, floorSpec{
		policy:  singleRunPolicy("shadow", singleRunCut),
		base:    map[string]string{"go/d/d.go": pinSource},
		changed: map[string]string{"go/p/p.go": pinSource, "go/d/testdata/case.json": "{}\n"},
	})

	SuiteBuildFloorChecks(context.Background(), in)

	if runs.plainCount("./p") != 0 || runs.plainCount("./d") != 1 || runs.runsOf("./p") != 1 {
		t.Errorf("plain runs p=%d d=%d, cover runs of p=%d; want the covered p cut and the data package d plain once", runs.plainCount("./p"), runs.plainCount("./d"), runs.runsOf("./p")-runs.plainCount("./p"))
	}
}

func TestSuiteBuildFloorChecks_AtShadowAPackageOutsideTheCoverSetWritesNoRecord(t *testing.T) {
	in, _, signals := newFloorRuns(t, floorSpec{
		policy:  singleRunPolicy("shadow", singleRunWatch),
		base:    map[string]string{"go/d/d.go": pinSource},
		changed: map[string]string{"go/p/p.go": pinSource, "go/d/testdata/case.json": "{}\n"},
	})

	SuiteBuildFloorChecks(context.Background(), in)

	got := map[string]bool{}
	for _, e := range signals.Recent() {
		if e.Code == CodeCoverSingleRunShadow {
			got[e.Fields["package"]] = true
		}
	}
	if !got["./p"] || got["./d"] {
		t.Errorf("shadow records for %v, want ./p only: ./d is outside the cover set", got)
	}
}

func TestSuiteBuildFloorChecks_AtEnforceAStageOffOfTheCoverRunKeepsThePlainRun(t *testing.T) {
	in, runs, _ := newFloorRuns(t, floorSpec{
		policy:  singleRunPolicy("off", singleRunCut),
		changed: map[string]string{"go/p/p.go": pinSource},
	})

	SuiteBuildFloorChecks(context.Background(), in)

	if runs.plainCount("./p") != 1 || runs.coverCount() != 0 {
		t.Errorf("plain %d cover %d, want the plain run kept and no cover run", runs.plainCount("./p"), runs.coverCount())
	}
}

func TestSuiteBuildFloorChecks_AtEnforceANotIntegrationFileKeepsThePlainRun(t *testing.T) {
	in, runs, _ := newFloorRuns(t, floorSpec{
		policy: singleRunPolicy("shadow", singleRunCut),
		changed: map[string]string{
			"go/p/p.go":      pinSource,
			"go/p/p_off.go":  "//go:build !integration\n\npackage p\n\nfunc off() {}\n",
			"go/p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestP(t *testing.T) { _ = A() }\n",
		},
	})

	SuiteBuildFloorChecks(context.Background(), in)

	if runs.plainCount("./p") != 1 {
		t.Errorf("plain runs of ./p = %d, want 1: a !integration file is not held by the cover run", runs.plainCount("./p"))
	}
}

func TestSuiteBuildFloorChecks_AtEnforceAPlumbingFaultRunsThePlainLoopOnce(t *testing.T) {
	for single, want := range map[string]int{singleRunCut: 1, singleRunWatch: 2} {
		in, runs, _ := newFloorRuns(t, floorSpec{
			policy:        singleRunPolicy("enforce", single),
			changed:       map[string]string{"go/p/p.go": pinSource},
			coverPlumbing: true,
		})

		SuiteBuildFloorChecks(context.Background(), in)

		if got := runs.plainCount("./p"); got != want {
			t.Errorf("single_run %q: plain runs after a plumbing fault = %d, want %d", single, got, want)
		}
	}
}

func TestSuiteBuildFloorChecks_AtEnforceAPlumbingFaultStillFailsOnARedPlainRun(t *testing.T) {
	in, runs, _ := newFloorRuns(t, floorSpec{
		policy:        singleRunPolicy("enforce", singleRunCut),
		changed:       map[string]string{"go/p/p.go": pinSource},
		plainRed:      map[string]int{"./p": 9},
		coverPlumbing: true,
	})

	out := strings.Join(SuiteBuildFloorChecks(context.Background(), in), "\n")

	if !strings.Contains(out, "./p: unit tests FAIL") || runs.plainCount("./p") != 2 {
		t.Errorf("failures %q, plain runs %d, want the red reported by the floor and one retake", out, runs.plainCount("./p"))
	}
}

func TestSuiteBuildFloorChecks_AtEnforceARedCoverRunKeepsItsFailureItsRetakeAndItsPlainRuns(t *testing.T) {
	in, runs, _ := newFloorRuns(t, floorSpec{
		policy:   singleRunPolicy("enforce", singleRunCut),
		changed:  map[string]string{"go/p/p.go": pinSource},
		coverRed: map[string]int{"./p": 9},
	})

	out := strings.Join(SuiteBuildFloorChecks(context.Background(), in), "\n")

	if !strings.Contains(out, "fail under -tags integration") || runs.plainCount("./p") != 1 || runs.coverCount() != 2 {
		t.Errorf("failures %q, plain %d, cover %d; want the red at its stage, one plain run and the retake", out, runs.plainCount("./p"), runs.coverCount())
	}
}

func TestSuiteBuildFloorChecks_AtEnforceAGreenRetakeOfARedCoverRunCutsThePlainRun(t *testing.T) {
	in, runs, _ := newFloorRuns(t, floorSpec{
		policy:   singleRunPolicy("shadow", singleRunCut),
		changed:  map[string]string{"go/p/p.go": pinSource},
		coverRed: map[string]int{"./p": 1},
	})

	out := SuiteBuildFloorChecks(context.Background(), in)

	if len(out) != 0 || runs.plainCount("./p") != 0 || runs.coverCount() != 2 {
		t.Errorf("failures %v, plain %d, cover %d; want green: the retake counts as the one proof", out, runs.plainCount("./p"), runs.coverCount())
	}
}

func TestSuiteBuildFloorChecks_AtEnforceARedNewTestOfTheCoverRunStillFails(t *testing.T) {
	in, _, signals := newFloorRuns(t, floorSpec{
		policy: singleRunPolicy("enforce", singleRunCut),
		changed: map[string]string{
			"go/p/p.go":      pinSource,
			"go/p/p_test.go": "package p\n\nimport \"testing\"\n\nfunc TestP(t *testing.T) { _ = A() }\n",
		},
		coverRed: map[string]int{"./p": 1},
	})

	out := strings.Join(SuiteBuildFloorChecks(context.Background(), in), "\n")

	if !strings.Contains(out, "fail under -tags integration") || len(newTestEvents(signals)) != 1 {
		t.Errorf("a new test that was red once fails the floor even when the retake is green; got %q", out)
	}
}

func TestSuiteBuildFloorChecks_AtEnforceARedPlainRunOfAPackageOutsideTheCoverSetStillFails(t *testing.T) {
	in, runs, _ := newFloorRuns(t, floorSpec{
		policy:   singleRunPolicy("shadow", singleRunCut),
		base:     map[string]string{"go/d/d.go": pinSource},
		changed:  map[string]string{"go/d/testdata/case.json": "{}\n"},
		plainRed: map[string]int{"./d": 9},
	})

	out := strings.Join(SuiteBuildFloorChecks(context.Background(), in), "\n")

	if !strings.Contains(out, "./d: unit tests FAIL") || runs.plainCount("./d") != 2 {
		t.Errorf("failures %q, plain runs %d, want the red named and retaken", out, runs.plainCount("./d"))
	}
}

func TestCoverChangedFailures_ReturnsTheCoveredSetOfAGreenRun(t *testing.T) {
	notIntegration := map[string]string{"go/p/p.go": pinSource, "go/p/p_off.go": "//go:build !integration\n\npackage p\n"}
	cases := []struct {
		name    string
		spec    floorSpec
		covered []string
	}{
		{"a green run", floorSpec{policy: singleRunPolicy("shadow", "")}, []string{"./p"}},
		{"a green retake of a red run", floorSpec{policy: singleRunPolicy("shadow", ""), coverRed: map[string]int{"./p": 1}}, []string{"./p"}},
		{"a red run", floorSpec{policy: singleRunPolicy("shadow", ""), coverRed: map[string]int{"./p": 9}}, nil},
		{"a plumbing fault", floorSpec{policy: singleRunPolicy("shadow", ""), coverPlumbing: true}, nil},
		{"the stage off", floorSpec{policy: singleRunPolicy("off", "")}, nil},
		{"a not-integration file", floorSpec{policy: singleRunPolicy("shadow", ""), changed: notIntegration}, nil},
	}
	for _, tc := range cases {
		spec := tc.spec
		if spec.changed == nil {
			spec.changed = map[string]string{"go/p/p.go": pinSource}
		}
		in, _, _ := newFloorRuns(t, spec)

		_, run := coverChangedFailures(context.Background(), in, floorChangedFiles(spec))
		defer run.release()

		var got []string
		for pkg := range run.covered {
			got = append(got, pkg)
		}
		slices.Sort(got)
		if !slices.Equal(got, tc.covered) {
			t.Errorf("%s: covered = %v, want %v", tc.name, got, tc.covered)
		}
		if wantProfile := tc.covered != nil || tc.name == "a not-integration file"; wantProfile != (run.profile != "") {
			t.Errorf("%s: profile %q, want it kept exactly after a green cover run", tc.name, run.profile)
		}
	}
}

func floorChangedFiles(spec floorSpec) []string {
	var paths []string
	for name := range spec.changed {
		paths = append(paths, name)
	}
	slices.Sort(paths)
	return paths
}

func TestCoveredPackage_ANotIntegrationFileKeepsThePlainRun(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"plain files only", map[string]string{"a.go": "package a\n", "a_test.go": "package a\n"}, true},
		{"an extra integration file", map[string]string{"a.go": "package a\n", "b_test.go": "//go:build integration\n\npackage a\n"}, true},
		{"a not-integration test file", map[string]string{"a.go": "package a\n", "c_test.go": "//go:build !integration\n\npackage a\n"}, false},
		{"a not-integration external test file", map[string]string{"a.go": "package a\n", "h_test.go": "//go:build !integration\n\npackage a_test\n"}, false},
		{"a not-integration source file", map[string]string{"a.go": "package a\n", "d.go": "//go:build !integration\n\npackage a\n"}, false},
		{"two package names", map[string]string{"a.go": "package a\n", "e.go": "package e\n"}, false},
		{"an integration file of another package", map[string]string{"a.go": "package a\n", "g.go": "//go:build integration\n\npackage g\n"}, false},
		{"only integration files", map[string]string{"f.go": "//go:build integration\n\npackage a\n"}, true},
	}
	for _, tc := range cases {
		module := tinyModule(t, map[string]string{})
		dir := filepath.Join(module, "pkg")
		for file, body := range tc.files {
			writeFileAt(t, filepath.Join(dir, file), body)
		}
		if got := coveredUnderTags(dir, []string{"integration"}); got != tc.want {
			t.Errorf("%s: coveredUnderTags = %t, want %t", tc.name, got, tc.want)
		}
	}
}

func TestScopedCoverFunc_AGreenRunWhoseProfileCannotBeReadIsAPlumbingFault(t *testing.T) {
	calmFloorHost(t)
	prev := coverPass
	coverPass = func(context.Context, int, string, string, []string, []string) (string, int) {
		return "", coverStatusOK
	}
	t.Cleanup(func() { coverPass = prev })
	moduleDir := tinyModule(t, map[string]string{"p/p.go": "package p\n\nfunc A() {}\n"})

	path, out, status := scopedCoverFunc(context.Background(), ReviewInput{Stderr: &strings.Builder{}}, moduleDir, []string{"./p"})

	if status != coverStatusPlumbingError || !strings.Contains(out, "go tool cover") || path == "" {
		t.Errorf("path = %q, out = %q, status = %d, want a plumbing fault that names go tool cover", path, out, status)
	}
}

func TestNamingFromProfile_AProfileThatGoToolCoverCannotReadSkipsTheNamingCheck(t *testing.T) {
	t.Parallel()
	moduleDir := tinyModule(t, map[string]string{"p/p.go": "package p\n\nfunc A() {}\n"})
	in := ReviewInput{cover: coverRun{profile: filepath.Join(t.TempDir(), "absent.out")}}

	scope := namingInput{moduleDir: moduleDir}

	if got := in.namingFromProfile(context.Background(), scope, []string{"./p"}); got != nil {
		t.Errorf("a profile that cannot be read must skip the naming check and not fail the floor; got %v", got)
	}
	if got := in.namingFromProfile(context.Background(), scope, nil); got != nil {
		t.Errorf("no cut package asks for no naming check; got %v", got)
	}
}

func TestNamingFromProfile_AReadableProfileReportsTheUnnamedExportOfACutPackage(t *testing.T) {
	t.Parallel()
	moduleDir := tinyModule(t, map[string]string{"p/p.go": "package p\n\nfunc Unnamed() int { return 1 }\n"})
	profile := filepath.Join(t.TempDir(), "cover.out")
	writeFileAt(t, profile, "mode: set\ntiny/p/p.go:3.22,3.33 1 1\n")
	in := ReviewInput{cover: coverRun{profile: profile}}

	got := in.namingFromProfile(context.Background(), namingInput{moduleDir: moduleDir, changed: []string{"go/p/p.go"}}, []string{"./p"})

	if len(got) != 1 || !strings.Contains(got[0], "apicover naming floor") {
		t.Errorf("a readable profile with an unnamed export must give the apicover naming floor failure; got %v", got)
	}
}

func TestSuiteBuildFloorChecks_AtShadowARedNamingRunOfAnEnforcedPackageRecordsAPlainRed(t *testing.T) {
	in, runs, signals := newFloorRuns(t, twoPackages(singleRunWatch))
	cover := coverPass
	coverPass = func(ctx context.Context, share int, dir, profile string, args, tags []string) (string, int) {
		if len(tags) == 0 && slices.Equal(args, []string{"./q"}) {
			return redOutput("./q", "TestQ"), coverStatusTestsFailed
		}
		return cover(ctx, share, dir, profile, args, tags)
	}

	SuiteBuildFloorChecks(context.Background(), in)

	var got map[string]string
	for _, e := range signals.Recent() {
		if e.Code == CodeCoverSingleRunShadow && e.Fields["package"] == "./q" {
			got = e.Fields
		}
	}
	if got["plain"] != "red" || got["disagree"] != "true" {
		t.Errorf("record of ./q = %v, want plain red and a disagreement after a red naming run; cover %v", got, runs.cover)
	}
}

func TestSuiteBuildFloorChecks_AtShadowAPlumbingFaultReportsARedPlainRunOnce(t *testing.T) {
	in, _, _ := newFloorRuns(t, floorSpec{
		policy:        singleRunPolicy("enforce", singleRunWatch),
		changed:       map[string]string{"go/p/p.go": pinSource},
		plainRed:      map[string]int{"./p": 9},
		coverPlumbing: true,
	})

	out := strings.Join(SuiteBuildFloorChecks(context.Background(), in), "\n")

	if got := strings.Count(out, "./p: unit tests FAIL"); got != 1 {
		t.Errorf("the red of ./p is reported %d times at shadow after a plumbing fault, want 1; got %q", got, out)
	}
}

func TestSingleRunStage_ShadowsWithNoRootAndWithACorruptPolicy(t *testing.T) {
	t.Parallel()
	corrupt := floorRoot(t, `{"cover_changed":`)
	for name, root := range map[string]string{"no root": "", "a corrupt policy": corrupt} {
		if got := singleRunStage(root, &strings.Builder{}); got != config.StageShadow {
			t.Errorf("%s: stage = %v, want shadow: the cut is a saving, never a safety floor", name, got)
		}
	}
	if got := singleRunStage(floorRoot(t, singleRunPolicy("shadow", "enforce")), &strings.Builder{}); got != config.StageEnforce {
		t.Errorf("an explicit enforce: stage = %v", got)
	}
}
