package inboxcmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxtest"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const hubItemBody = `{"id":"hub-cmd-whole","kind":"feature","priority_class":"debuggability","weight":0.5,` +
	`"title":"whole cmd hub dir","files":["go/cmd/evolve"],` +
	`"summary":"Probe whole hub intake.","fix":"Name cmd_<verb>.go instead.",` +
	`"acceptance":["intake refuses at enforce"]}`

const namedHubItemBody = `{"id":"hub-cmd-named","kind":"feature","priority_class":"debuggability","weight":0.5,` +
	`"title":"named cmd hub file","files":["go/cmd/evolve/cmd_inbox.go"],` +
	`"summary":"Probe named hub file intake.","fix":"Keep file named.",` +
	`"acceptance":["named files pass at enforce"]}`

func hubStageRoot(t *testing.T, stage string) string {
	t.Helper()
	root := inboxtest.EmptyRoot(t)
	t.Setenv("EVOLVE_PROJECT_ROOT", root)
	if stage != "" {
		inboxtest.WriteFile(t, filepath.Join(root, ".evolve", "policy.json"), `{"inbox":{"curator":{"hub_files":{"stage":"`+stage+`"}}}}`)
	}
	return root
}

func hubStageDeps() Deps {
	deps := testDeps()
	deps.NewSignalCenter = func(role, projectRoot, evolveDir string, console io.Writer) (*signalcenter.Center, func()) {
		c := signalcenter.New()
		c.Subscribe(signalcenter.ConsoleSink(console))
		return c, c.Flush
	}
	return deps
}

func addWithHubDeps(body string) (int, string) {
	var stdout, stderr bytes.Buffer
	rc := Run([]string{"add", "--file", "-"}, strings.NewReader(body), &stdout, &stderr, hubStageDeps())
	return rc, stderr.String()
}

func inboxEntries(t *testing.T, root string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(root, ".evolve", "inbox", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

func TestCmd_InboxAdd_HubFilesEnforceRefusesAndFilesNothing(t *testing.T) {
	root := hubStageRoot(t, "enforce")

	rc, stderr := addWithHubDeps(hubItemBody)

	if rc != exitRefused {
		t.Fatalf("rc = %d stderr = %q, want %d", rc, stderr, exitRefused)
	}
	for _, want := range []string{"INBOX_HUB_FILES_UNNAMED", "go/cmd/evolve", "inbox.curator.hub_files.stage", "cmd_<verb>.go"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr = %q, want it to name %q", stderr, want)
		}
	}
	if got := inboxEntries(t, root); len(got) != 0 {
		t.Errorf("filed %v, want nothing written", got)
	}
}

func TestCmd_InboxAdd_HubFilesShadowAndDefaultFileTheItemAndKeepTheSignal(t *testing.T) {
	for name, stage := range map[string]string{"default": "", "shadow": "shadow"} {
		root := hubStageRoot(t, stage)

		rc, stderr := addWithHubDeps(hubItemBody)

		if rc != exitOK || !strings.Contains(stderr, "INBOX_HUB_FILES_UNNAMED") {
			t.Errorf("%s: rc = %d stderr = %q, want 0 with the signal", name, rc, stderr)
		}
		if got := inboxEntries(t, root); len(got) != 1 {
			t.Errorf("%s: filed %v, want one item", name, got)
		}
	}
}

func TestCmd_InboxAdd_HubFilesEnforceAcceptsAnItemThatNamesItsFiles(t *testing.T) {
	root := hubStageRoot(t, "enforce")

	rc, stderr := addWithHubDeps(namedHubItemBody)

	if rc != exitOK || strings.Contains(stderr, "INBOX_HUB_FILES_UNNAMED") {
		t.Fatalf("rc = %d stderr = %q, want 0 and no hub signal", rc, stderr)
	}
	if got := inboxEntries(t, root); len(got) != 1 {
		t.Errorf("filed %v, want one item", got)
	}
}

func TestCmd_InboxAdd_HubFilesOffFilesTheItemSilently(t *testing.T) {
	root := hubStageRoot(t, "off")

	rc, stderr := addWithHubDeps(hubItemBody)

	if rc != exitOK || strings.Contains(stderr, "INBOX_HUB_FILES_UNNAMED") {
		t.Fatalf("rc = %d stderr = %q, want 0 and no hub signal", rc, stderr)
	}
	if got := inboxEntries(t, root); len(got) != 1 {
		t.Errorf("filed %v, want one item", got)
	}
}

func TestCmd_InboxAdd_HubFilesUnknownStageValueFailsTheSameWayAsOtherStageKeys(t *testing.T) {
	root := hubStageRoot(t, "")
	inboxtest.WriteFile(t, filepath.Join(root, ".evolve", "policy.json"), `{"inbox":{"curator":{"hub_files":{"stage":"warn"}}}}`)
	otherRoot := hubStageRoot(t, "")
	inboxtest.WriteFile(t, filepath.Join(otherRoot, ".evolve", "policy.json"), `{"inbox":{"curator":{"trailer":{"stage":"warn"}}}}`)
	want, _ := addWithHubDeps(hubItemBody)

	t.Setenv("EVOLVE_PROJECT_ROOT", root)
	rc, _ := addWithHubDeps(hubItemBody)

	if rc == exitOK || rc != want {
		t.Errorf("rc = %d, want the nonzero code %d the trailer stage key gives", rc, want)
	}
	if _, err := os.Stat(filepath.Join(root, ".evolve", "inbox")); err != nil || len(inboxEntries(t, root)) != 0 {
		t.Errorf("a bad policy must file nothing (stat err %v)", err)
	}
}
