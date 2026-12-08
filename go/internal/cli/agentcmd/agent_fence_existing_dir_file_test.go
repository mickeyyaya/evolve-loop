package agentcmd

import (
	"os"
	"strings"
	"testing"
)

const existingFileRule = "an existing file of a --writable-dir DIR needs --writable"

func existingDirFileWrites() map[string]string {
	return map[string]string{
		"go/x.go":        "package x // seat edit\n",
		"go/gen/keep.go": "package gen // seat edit of an existing file\n",
		"go/gen/new.go":  "package gen // new\n",
	}
}

func TestAgentRun_ASeatThatEditsAnExistingFileOfAWritableDirIsRevertedAndTheWarnNamesTheFileThePatchAndTheRule(t *testing.T) {
	grants := map[string][]string{
		"a file grant and a directory grant": {"--writable", "go/x.go", "--writable-dir", "go/gen"},
		"a directory grant only":             {"--writable-dir", "go/gen"},
	}
	for name, grant := range grants {
		t.Run(name, func(t *testing.T) {
			root := project(t)
			wt := seatWorktree(t)
			fb := &fakeBridge{artifact: builderReport, onLaunch: seatWrites(t, existingDirFileWrites())}

			code, _, stderr := runJSON(t, depsWith(fb), builderArgs(root, append([]string{"--worktree", wt}, grant...)...), "build item X")

			if code != exitFenceRevert {
				t.Fatalf("exit %d stderr=%s, want %d", code, stderr, exitFenceRevert)
			}
			if got, _ := readSeatFile(wt, "go/gen/keep.go"); got != seatBase["go/gen/keep.go"] {
				t.Errorf("an existing file of the granted directory was not restored: %q", got)
			}
			if got, kept := readSeatFile(wt, "go/gen/new.go"); !kept || got != "package gen // new\n" {
				t.Errorf("the new file of the granted directory did not survive: kept=%v content=%q", kept, got)
			}
			if !warnLineNaming(stderr, "go/gen/keep.go", existingFileRule) {
				t.Errorf("no WARN line names go/gen/keep.go and states %q:\n%s", existingFileRule, stderr)
			}
			if warnLineNaming(stderr, "go/gen/new.go") {
				t.Errorf("the WARN line names the kept new file go/gen/new.go:\n%s", stderr)
			}
			if warnLineNaming(stderr, "read-only phase") {
				t.Errorf("a writer seat must not be told it is a read-only phase:\n%s", stderr)
			}
		})
	}
}

func TestAgentRun_TheWarnOfAnExistingFileRevertUnderAWritableDirNamesASavedPatchThatHoldsTheFile(t *testing.T) {
	root := project(t)
	wt := seatWorktree(t)
	fb := &fakeBridge{artifact: builderReport, onLaunch: seatWrites(t, existingDirFileWrites())}

	code, _, stderr := runJSON(t, depsWith(fb), builderArgs(root, "--worktree", wt, "--writable-dir", "go/gen"), "build item X")

	if code != exitFenceRevert {
		t.Fatalf("exit %d stderr=%s, want %d", code, stderr, exitFenceRevert)
	}
	match := warnPatchPathPattern.FindStringSubmatch(stderr)
	if match == nil {
		t.Fatalf("the WARN line names no reverted patch path:\n%s", stderr)
	}
	raw, err := os.ReadFile(match[1])
	if err != nil {
		t.Fatalf("the named patch %s is not readable: %v", match[1], err)
	}
	if !strings.Contains(string(raw), "go/gen/keep.go") {
		t.Errorf("the saved patch does not hold go/gen/keep.go:\n%s", raw)
	}
}

func TestAgentRun_TheConsoleRerunsASeatWithTheExistingFileGrantedByWritableAndTheEditSurvives(t *testing.T) {
	root := project(t)
	wt := seatWorktree(t)
	fb := &fakeBridge{artifact: builderReport, onLaunch: seatWrites(t, existingDirFileWrites())}
	deps := depsWith(fb)

	firstCode, _, _ := runJSON(t, deps, builderArgs(root, "--worktree", wt, "--writable-dir", "go/gen"), "build item X")
	secondCode, _, secondStderr := runJSON(t, deps, builderArgs(root, "--worktree", wt, "--writable-dir", "go/gen", "--writable", "go/gen/keep.go", "--writable", "go/x.go"), "build item X")

	if firstCode != exitFenceRevert || secondCode != 0 {
		t.Fatalf("first exit %d, second exit %d stderr=%s, want %d then 0", firstCode, secondCode, secondStderr, exitFenceRevert)
	}
	if got, _ := readSeatFile(wt, "go/gen/keep.go"); got != "package gen // seat edit of an existing file\n" {
		t.Errorf("the file granted by --writable lost the seat edit: %q", got)
	}
	if lines := warnLines(secondStderr); len(lines) != 0 {
		t.Errorf("the corrected grant must print no WARN line: %v", lines)
	}
}
