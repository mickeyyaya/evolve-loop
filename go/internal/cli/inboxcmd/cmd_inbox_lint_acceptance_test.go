package inboxcmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
)

func TestLintMissingFields_AnItemWithOnlyBlankAcceptanceLinesIsFlagged(t *testing.T) {
	t.Parallel()
	var stderr bytes.Buffer
	lintMissingFields([]inboxbatch.Item{
		{ID: "blank", Title: "t", Summary: []byte(`"s"`), Acceptance: []string{"", "  "}},
		{ID: "none", Title: "t", Summary: []byte(`"s"`)},
		{ID: "sound", Title: "t", Summary: []byte(`"s"`), Acceptance: []string{"", "one"}},
	}, &stderr)
	out := stderr.String()
	for _, id := range []string{"blank", "none"} {
		if !strings.Contains(out, "inbox lint: warning: "+id+": missing acceptance") {
			t.Errorf("output = %q, want a missing acceptance warning for %s", out, id)
		}
	}
	if strings.Contains(out, "sound") {
		t.Errorf("output = %q, want no warning for an item with an acceptance line", out)
	}
}
