package inboxcmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/heldproposal"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxtest"
)

func heldShowRoot(t *testing.T) string {
	t.Helper()
	root := inboxtest.EmptyRoot(t)
	inboxtest.SeedItems(t, root, map[string]string{
		"processing/cycle-2801/claimed-held.json":  `{"id":"claimed-held","kind":"feature","title":"held"}`,
		"processing/cycle-2802/claimed-other.json": `{"id":"claimed-other","kind":"feature","title":"other"}`,
	})
	rec := heldproposal.Record{Cycle: 2801, Status: heldproposal.StatusHeld, Tree: "t2801", At: time.Unix(1_790_000_000, 0).UTC()}
	if err := heldproposal.WriteRecord(filepath.Join(root, ".evolve"), rec); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCmd_InboxShow_HeldBranchNamesHeldForOperatorAndTheCycle(t *testing.T) {
	root := heldShowRoot(t)
	var out, errb bytes.Buffer

	rc := Run([]string{"show", "--project-root", root, "claimed-held"}, nil, &out, &errb, testDeps())

	if rc != 0 {
		t.Fatalf("rc = %d, stderr %q", rc, errb.String())
	}
	if !strings.Contains(out.String(), "claimed-held: "+heldproposal.StatusHeld+" (cycle 2801)") {
		t.Errorf("stdout lacks the held line:\n%s", out.String())
	}
}

func TestCmd_InboxShow_HeldBranchNotHeldCycleKeepsItsOldStatus(t *testing.T) {
	root := heldShowRoot(t)
	var out, errb bytes.Buffer

	rc := Run([]string{"show", "--project-root", root, "claimed-other"}, nil, &out, &errb, testDeps())

	if rc != 1 || !strings.Contains(errb.String(), "not pending") || strings.Contains(out.String()+errb.String(), heldproposal.StatusHeld) {
		t.Errorf("rc = %d stdout %q stderr %q, want the old rc 1 not-pending line", rc, out.String(), errb.String())
	}
}

func TestCmd_InboxShow_HeldBranchJSONNamesTheStatusAndTheCycle(t *testing.T) {
	root := heldShowRoot(t)
	var out, errb bytes.Buffer

	rc := Run([]string{"show", "--project-root", root, "--json", "claimed-held"}, nil, &out, &errb, testDeps())

	if rc != 0 || !strings.Contains(out.String(), `"status": "held-for-operator"`) || !strings.Contains(out.String(), `"reason": "cycle 2801"`) || !strings.Contains(out.String(), ".evolve/inbox/processing/cycle-2801/claimed-held.json") {
		t.Errorf("rc = %d stdout %q stderr %q", rc, out.String(), errb.String())
	}
}
