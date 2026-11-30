package recurrence

import (
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxtest"
)

func TestFindItem_IgnoresParkedAndProcessedCopies(t *testing.T) {
	const body = `{"id":"recurring-item"}`
	cases := []struct {
		name   string
		copies []string
		want   itemState
	}{
		{"a root copy", []string{"recurring-item.json"}, itemOpen},
		{"a claim", []string{"processing/cycle-1061/recurring-item.json"}, itemClaimed},
		{"a parked origin conflict alone", []string{"origin-conflicts/cycle-1061/recurring-item.json"}, itemAbsent},
		{"a processed copy alone", []string{"processed/cycle-1050/recurring-item.json"}, itemAbsent},
		{"a claim beside a parked origin conflict", []string{"processing/cycle-1061/recurring-item.json", "origin-conflicts/cycle-1061/recurring-item.json"}, itemClaimed},
		{"a claim beside a processed copy", []string{"processing/cycle-1061/recurring-item.json", "processed/cycle-1050/recurring-item.json"}, itemClaimed},
		{"a root copy beside a parked origin conflict", []string{"recurring-item.json", "origin-conflicts/cycle-1061/recurring-item.json"}, itemOpen},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, rel := range tc.copies {
				inboxtest.WriteFile(t, filepath.Join(dir, filepath.FromSlash(rel)), body)
			}
			if got := findItem(dir, "recurring-item"); got != tc.want {
				t.Errorf("findItem = %v; want %v", got, tc.want)
			}
		})
	}
}
