//go:build acs

package cycle2677

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/covchanged"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	corePkg = "./internal/core"
	shipPkg = "./internal/phases/ship"
	wavePkg = "./internal/wave"
	baseRef = "refs/remotes/origin/main"

	coreCoverRun = "Moved|Carry|Hop|Rebind|Pending|Recover|Identity|Unwind|Route|Rebas|Composition"
	shipCoverRun = "Carry|Binding|Rebound|Rebind|Hop"
	waveCoverRun = "ReadCycles|Moved"
)

func exactNamesPattern(names []string) string {
	return "^(" + strings.Join(names, "|") + ")$"
}

func runNamedTests(t *testing.T, pkg string, names ...string) {
	t.Helper()
	spec := acsassert.GoTestSpec{Dir: acsassert.GoModuleDir(t), Package: pkg, Names: names}
	spec.Pattern = exactNamesPattern(names)
	acsassert.GoTests(t, spec)
}

func TestC2677_001_a_second_main_move_after_a_rebind_takes_the_rebind_path_with_no_audit_dispatch(t *testing.T) {
	runNamedTests(t, corePkg,
		"TestPendingAuditedChange_ASecondMainMoveAfterARebindStillHoldsTheAuditedChange",
		"TestRunCycleFromPhase_ASecondMovedMainAfterARebindRebindsAgainWithoutAnAuditRound",
		"TestRecoverFromShipError_ASecondMainMoveAtTheAtomicShipStageCarriesTheAuditedChangeAgain")
}

func TestC2677_002_the_real_ship_binding_accepts_the_latest_carry_of_the_audit_and_refuses_the_earlier_one(t *testing.T) {
	runNamedTests(t, shipPkg,
		"TestVerifyAuditBinding_ASecondMovedMainShipsOnTheLatestCarryOfTheSameAudit",
		"TestVerifyAuditBinding_ASecondMovedMainRefusesTheEarlierCarryThatNamesTheFirstMain")
}

func TestC2677_003_a_fourth_hop_and_a_hop_that_is_not_the_audited_change_re_audit_as_today(t *testing.T) {
	runNamedTests(t, corePkg,
		"TestRunCycleFromPhase_AFourthMovedMainAuditsAgainAfterThreeCarries",
		"TestRecoverFromShipError_ASecondHopThatTouchesALaneFileDoesNotCarry")
}

func TestC2677_004_the_wave_report_counts_the_carries_and_the_re_audits_a_moved_main_caused(t *testing.T) {
	runNamedTests(t, wavePkg,
		"TestReadCycles_ACycleCountsTheCarriesAndTheReauditsThatAMovedMainCaused",
		"TestReadCycles_ACycleWithoutAMovedMainReportsNoCarryCount")
}

func coverProfileOf(t *testing.T, goDir, pkg, run string) []string {
	t.Helper()
	profile := filepath.Join(t.TempDir(), "cover.out")
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(goDir, "go", "test", "-count=1", "-covermode=set", "-coverprofile="+profile, "-run", run, pkg)
	if err != nil || code != 0 {
		t.Fatalf("go test %s -run %q exited %d (err=%v)\n%s\n%s", pkg, run, code, err, acsassert.OutputTail(stdout, 20), acsassert.OutputTail(stderr, 10))
	}
	body, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(body)), "\n")
}

func TestC2677_005_every_changed_function_in_the_three_packages_is_fully_covered_by_the_carry_tests(t *testing.T) {
	goDir := acsassert.GoModuleDir(t)
	merged := []string{"mode: set"}
	for pkg, run := range map[string]string{corePkg: coreCoverRun, shipPkg: shipCoverRun, wavePkg: waveCoverRun} {
		merged = append(merged, coverProfileOf(t, goDir, pkg, run)[1:]...)
	}
	profile := filepath.Join(t.TempDir(), "merged.out")
	if err := os.WriteFile(profile, []byte(strings.Join(merged, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	verdict, err := covchanged.Workspace{ModuleDir: goDir, Run: sysexec.DefaultRunner}.Check(context.Background(), covchanged.Options{
		Base: baseRef, Profile: profile, Tags: covchanged.DefaultTags,
		Packages: covchanged.PackageSet{"internal/core": true, "internal/phases/ship": true, "internal/wave": true},
	})
	if err != nil {
		t.Fatalf("covchanged: %v", err)
	}
	if verdict.Changed == 0 {
		t.Fatal("no production function changed in core, ship or wave: the carry fix is absent")
	}
	if !verdict.Clean() {
		t.Errorf("changed functions below 100%% coverage:\n%s", strings.Join(verdict.Problems(), "\n"))
	}
}

func changedGoFiles(t *testing.T, root string) (tracked, untracked []string) {
	t.Helper()
	list := func(args ...string) []string {
		stdout, stderr, code, err := acsassert.SubprocessOutput("git", append([]string{"-C", root}, args...)...)
		if err != nil || code != 0 {
			t.Fatalf("git %v exited %d (err=%v): %s", args, code, err, stderr)
		}
		var files []string
		for _, f := range strings.Split(strings.TrimSpace(stdout), "\n") {
			if strings.HasPrefix(f, "go/") && strings.HasSuffix(f, ".go") {
				files = append(files, f)
			}
		}
		return files
	}
	mergeBase, _, _, _ := acsassert.SubprocessOutput("git", "-C", root, "merge-base", "HEAD", baseRef)
	return list("diff", "--name-only", strings.TrimSpace(mergeBase)), list("ls-files", "--others", "--exclude-standard")
}

func addedCommentLines(t *testing.T, root, file string, untracked bool) []string {
	t.Helper()
	var added []string
	if untracked {
		body, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		added = strings.Split(string(body), "\n")
	} else {
		mergeBase, _, _, _ := acsassert.SubprocessOutput("git", "-C", root, "merge-base", "HEAD", baseRef)
		diff, _, _, _ := acsassert.SubprocessOutput("git", "-C", root, "diff", "-U0", strings.TrimSpace(mergeBase), "--", file)
		for _, line := range strings.Split(diff, "\n") {
			if body, ok := strings.CutPrefix(line, "+"); ok && !strings.HasPrefix(line, "+++") {
				added = append(added, body)
			}
		}
	}
	var comments []string
	for _, line := range added {
		text := strings.TrimSpace(line)
		isComment := strings.HasPrefix(text, "//") || strings.HasPrefix(text, "/*")
		machineRead := strings.HasPrefix(text, "//go:") || strings.HasPrefix(text, "// acs-predicate:")
		if isComment && !machineRead {
			comments = append(comments, file+": "+text)
		}
	}
	return comments
}

func TestC2677_006_the_change_adds_no_code_comment_and_does_change_production_code(t *testing.T) {
	root := acsassert.RepoRoot(t)
	tracked, untracked := changedGoFiles(t, root)
	production := 0
	for _, file := range append(append([]string{}, tracked...), untracked...) {
		if !strings.HasSuffix(file, "_test.go") && strings.HasPrefix(file, "go/internal/") {
			production++
		}
	}
	if production == 0 {
		t.Fatal("no production Go file changed under go/internal: the carry fix is absent")
	}
	for _, file := range tracked {
		for _, comment := range addedCommentLines(t, root, file, false) {
			t.Errorf("added code comment: %s", comment)
		}
	}
	for _, file := range untracked {
		for _, comment := range addedCommentLines(t, root, file, true) {
			t.Errorf("added code comment: %s", comment)
		}
	}
}

func changedDocs(t *testing.T, root string) []string {
	t.Helper()
	mergeBase, _, _, _ := acsassert.SubprocessOutput("git", "-C", root, "merge-base", "HEAD", baseRef)
	stdout, _, _, _ := acsassert.SubprocessOutput("git", "-C", root, "diff", "--name-only", strings.TrimSpace(mergeBase), "--", "docs/architecture/")
	untracked, _, _, _ := acsassert.SubprocessOutput("git", "-C", root, "ls-files", "--others", "--exclude-standard", "--", "docs/architecture/")
	var files []string
	for _, f := range strings.Split(strings.TrimSpace(stdout+"\n"+untracked), "\n") {
		if strings.HasSuffix(f, ".md") {
			files = append(files, f)
		}
	}
	return files
}

func TestC2677_007_the_adr_note_and_the_core_and_ship_package_notes_state_the_hop_rule_in_ste(t *testing.T) {
	root := acsassert.RepoRoot(t)
	changed := changedDocs(t, root)
	wantNotes := map[string]bool{"docs/architecture/packages/internal-core.md": false, "docs/architecture/packages/internal-phases-ship.md": false}
	adrChanged := false
	for _, file := range changed {
		if _, tracked := wantNotes[file]; tracked {
			wantNotes[file] = true
		}
		if strings.HasPrefix(file, "docs/architecture/adr/") {
			adrChanged = true
		}
	}
	for note, touched := range wantNotes {
		if !touched {
			t.Errorf("%s is not changed: the hop rule is not recorded there", note)
		}
	}
	if !adrChanged {
		t.Error("no ADR note under docs/architecture/adr/ is added or changed")
	}
	for _, file := range changed {
		body, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatal(err)
		}
		if (strings.Contains(file, "/adr/") || wantNotes[file]) && !strings.Contains(strings.ToLower(string(body)), "hop") {
			t.Errorf("%s does not state the hop rule (the word hop is absent)", file)
		}
	}
	if len(changed) == 0 {
		t.Fatal("no architecture document changed")
	}
	args := append([]string{"run", "./cmd/evolve", "docs", "ste-lint", "--strict", "--project-root", root}, absolute(root, changed)...)
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", args...)
	if code != 0 || err != nil {
		t.Errorf("ste-lint --strict exited %d (err=%v)\nstdout:\n%s\nstderr:\n%s", code, err, stdout, stderr)
	}
}

func absolute(root string, rels []string) []string {
	out := make([]string, len(rels))
	for i, rel := range rels {
		out[i] = filepath.Join(root, rel)
	}
	return out
}
