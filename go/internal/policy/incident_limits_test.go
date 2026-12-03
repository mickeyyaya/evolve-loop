package policy_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestIncidentEvidenceLimits_DefaultsAndOverrides(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		json       string
		wantSource int
		wantArch   int
	}{
		{"set", `{"incident":{"evidence":{"source_cap_bytes":4000,"archive_cap_bytes":900000}}}`, 4000, 900000},
		{"non-positive", `{"incident":{"evidence":{"source_cap_bytes":-1,"archive_cap_bytes":0}}}`, 0, 0},
		{"absent", `{}`, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, err := policy.Parse([]byte(tc.json))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			source, archive := p.IncidentEvidenceSourceCapBytes(), p.IncidentEvidenceArchiveCapBytes()
			if tc.wantSource > 0 && (source != tc.wantSource || archive != tc.wantArch) {
				t.Errorf("caps = %d and %d, want %d and %d", source, archive, tc.wantSource, tc.wantArch)
			}
			if tc.wantSource == 0 && (source <= 0 || archive <= 0 || source > p.IncidentEvidenceBudgetBytes() || archive < p.IncidentEvidenceBudgetBytes()) {
				t.Errorf("defaults %d and %d must be positive, the source cap at most the budget %d and the archive cap at least the budget", source, archive, p.IncidentEvidenceBudgetBytes())
			}
		})
	}
}
