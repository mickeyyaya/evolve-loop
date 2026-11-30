package inboxcmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxtest"
)

func TestCmd_InboxClaims_ListsParkedOriginConflicts(t *testing.T) {
	inboxtest.CurationRoot(t, map[string]string{
		"processing/cycle-1837/live.json":               `{"id":"live"}`,
		"origin-conflicts/cycle-1837/parked-alpha.json": `{"id":"parked-alpha"}`,
		"origin-conflicts/cycle-1828/parked-beta.json":  `{"id":"parked-beta"}`,
	})
	var stdout, stderr bytes.Buffer
	if rc := runInboxCmd([]string{"claims"}, nil, &stdout, &stderr); rc != 0 {
		t.Fatalf("rc = %d stderr = %q", rc, stderr.String())
	}
	for _, want := range []string{"parked-alpha", "parked-beta", "live  cycle-1837"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout.String())
		}
	}
	counted := false
	for _, line := range strings.Split(stdout.String(), "\n") {
		if strings.Contains(strings.ToLower(line), "parked") && strings.Contains(line, "2") && !strings.Contains(line, "parked-") {
			counted = true
		}
	}
	if !counted {
		t.Errorf("no summary line counts the 2 parked origin conflicts:\n%s", stdout.String())
	}
	stdout.Reset()
	if rc := runInboxCmd([]string{"claims", "--json"}, nil, &stdout, &stderr); rc != 0 {
		t.Fatalf("--json rc = %d stderr = %q", rc, stderr.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("--json is not an object: %v\n%s", err, stdout.String())
	}
	for _, want := range []string{"parked-alpha", "parked-beta"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("--json lacks %q:\n%s", want, stdout.String())
		}
	}
}
