package inboxcmd

import (
	"bytes"
	"encoding/json"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxtest"
	"slices"
	"strings"
	"testing"
)

type listedJSON struct {
	Item struct {
		ID string `json:"id"`
	} `json:"item"`
	Path   string `json:"path"`
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func listJSON(t *testing.T, root string, args ...string) []listedJSON {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if rc := runInboxCmd(append([]string{"list", "--project-root", root, "--json"}, args...), nil, &stdout, &stderr); rc != 0 {
		t.Fatalf("list %v: rc = %d stderr = %q", args, rc, stderr.String())
	}
	var out []listedJSON
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("%v: %s", err, stdout.String())
	}
	return out
}

func listedIDs(items []listedJSON) []string {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.Item.ID
	}
	slices.Sort(ids)
	return ids
}

func TestCmd_InboxList_ConsoleStatusIsExactlyWhatBatchesCallsOperatorOwned(t *testing.T) {
	t.Parallel()
	root := inboxtest.EmptyRoot(t)
	inboxtest.SeedItems(t, root, map[string]string{
		"a.json": readyItem,
		"b.json": consoleItem,
		"c.json": waitingItem,
		"d.json": `{"id":"routed-one","kind":"feature","weight":0.2,"route":"console-manual"}`,
		"e.json": `{"id":"protected-one","kind":"bug","weight":0.2,"files":["go/internal/guards/phase.go"]}`,
	})
	var stdout, stderr bytes.Buffer
	if rc := runInboxCmd([]string{"batches", "--project-root", root, "--json"}, nil, &stdout, &stderr); rc != 0 {
		t.Fatalf("batches: rc = %d", rc)
	}
	var batches inboxBatchesDoc
	if err := json.Unmarshal(stdout.Bytes(), &batches); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, ex := range batches.ConsoleRouted {
		want = append(want, ex.Item.ID)
	}
	slices.Sort(want)

	got := listJSON(t, root, "--status", "console")

	if !slices.Equal(listedIDs(got), want) || len(want) != 3 {
		t.Errorf("list --status console = %v, batches' operator-owned = %v", listedIDs(got), want)
	}
	for _, it := range got {
		if it.Status != "console" || it.Reason == "" || !strings.HasPrefix(it.Path, ".evolve/inbox/") {
			t.Errorf("entry = %+v, want its status, reason and path", it)
		}
	}
}

func TestCmd_InboxList_FiltersByStatusKindAndRoute(t *testing.T) {
	t.Parallel()
	root := inboxtest.EmptyRoot(t)
	inboxtest.SeedItems(t, root, map[string]string{
		"a.json": readyItem,
		"b.json": consoleItem,
		"c.json": waitingItem,
		"d.json": `{"id":"routed-one","kind":"feature","weight":0.2,"route":"console-manual"}`,
	})
	for name, tc := range map[string]struct {
		args []string
		want []string
	}{
		"everything":          {nil, []string{"console-one", "ready-one", "routed-one", "waiting-one"}},
		"ready":               {[]string{"--status", "ready"}, []string{"ready-one"}},
		"waiting":             {[]string{"--status", "waiting"}, []string{"waiting-one"}},
		"a kind":              {[]string{"--kind", "pipeline-repair"}, []string{"console-one"}},
		"a route":             {[]string{"--route", "console-manual"}, []string{"routed-one"}},
		"a kind and a status": {[]string{"--kind", "feature", "--status", "console"}, []string{"routed-one"}},
	} {
		if got := listedIDs(listJSON(t, root, tc.args...)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: list = %v, want %v", name, got, tc.want)
		}
	}
}

func TestCmd_InboxList_PrintsOneLinePerItem(t *testing.T) {
	t.Parallel()
	root := menuRoot(t)
	var stdout, stderr bytes.Buffer

	rc := runInboxCmd([]string{"list", "--project-root", root, "--status", "waiting"}, nil, &stdout, &stderr)

	if rc != 0 || !strings.Contains(stdout.String(), "waiting-one") || !strings.Contains(stdout.String(), "deps unmet: needs ready-one") ||
		strings.Contains(stdout.String(), "console-one") {
		t.Errorf("rc = %d stdout = %q", rc, stdout.String())
	}
}

func TestCmd_InboxList_RefusesABadFilter(t *testing.T) {
	t.Parallel()
	root := menuRoot(t)
	for _, args := range [][]string{{"list", "--project-root", root, "--status", "claimed"}, {"list", "--project-root", root, "extra"}, {"list", "--project-root", root, "--kind"}} {
		var stdout, stderr bytes.Buffer
		if rc := runInboxCmd(args, nil, &stdout, &stderr); rc != 10 {
			t.Errorf("%v: rc = %d, want 10", args, rc)
		}
	}
}

func TestCmd_InboxList_TextNamesTheResolvedRootBeforeTheCount(t *testing.T) {
	t.Parallel()
	root := menuRoot(t)
	var stdout, stderr bytes.Buffer

	rc := runInboxCmd([]string{"list", "--project-root", root}, nil, &stdout, &stderr)

	lines := strings.Split(stdout.String(), "\n")
	if rc != 0 || lines[0] != "root: "+root || !strings.HasSuffix(lines[1], "item(s)") {
		t.Errorf("rc = %d stdout = %q, want %q then the count", rc, stdout.String(), "root: "+root)
	}
}

func TestCmd_InboxList_JSONNamesTheRootOnStderrAndKeepsStdoutABareArray(t *testing.T) {
	t.Parallel()
	root := menuRoot(t)
	var stdout, stderr bytes.Buffer

	rc := runInboxCmd([]string{"list", "--project-root", root, "--json"}, nil, &stdout, &stderr)

	var out []listedJSON
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil || rc != 0 || len(out) == 0 {
		t.Fatalf("rc = %d err = %v stdout = %q, want a bare array", rc, err, stdout.String())
	}
	if stderr.String() != "root: "+root+"\n" {
		t.Errorf("stderr = %q, want %q", stderr.String(), "root: "+root+"\n")
	}
}
