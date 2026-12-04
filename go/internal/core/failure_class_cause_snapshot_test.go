package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestAssembleFailureDigest_CapturesFirstErrorLinesAndFloorHeaderFallback(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		reasons []string
		want    []string
	}{
		{
			name:    "floor header with body",
			reasons: []string{floorReasonWith(alphaCauseLine)},
			want:    []string{alphaCauseLine, "shrink the function back to its base size"},
		},
		{
			name:    "floor header only",
			reasons: []string{floorReasonHead + "1" + floorReasonCount + " — fix these exactly before handoff:"},
			want:    []string{floorReasonHead + "1" + floorReasonCount + " — fix these exactly before handoff:"},
		},
		{
			name:    "capped at max cause lines across reasons",
			reasons: []string{"first line\nsecond line", "third line\nfourth line"},
			want:    []string{"first line", "second line", "third line"},
		},
		{
			name:    "capped within single reason",
			reasons: []string{"line1\nline2\nline3\nline4"},
			want:    []string{"line1", "line2", "line3"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ws := t.TempDir()
			if err := os.MkdirAll(ws, 0o755); err != nil {
				t.Fatal(err)
			}
			writeJSON(t, ws, "audit-fail-reason.json", map[string]any{"schema_version": 1, "phase": "build", "reasons": tc.reasons})
			d, err := AssembleFailureDigest(3501, ws, nil)
			if err != nil {
				t.Fatalf("AssembleFailureDigest: %v", err)
			}
			if !reflect.DeepEqual(d.ErrorLines, tc.want) {
				t.Fatalf("ErrorLines = %q, want %q", d.ErrorLines, tc.want)
			}
		})
	}
}

func TestFailureClass_EmptyRecordDirDoesNotFail(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	ws := filepath.Join(root, ".evolve", "runs", "cycle-3502")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	writeJSON(t, ws, "audit-fail-reason.json", map[string]any{"schema_version": 1, "phase": "build", "reasons": []string{"first error"}})
	d, err := AssembleFailureDigest(3502, ws, nil)
	if err != nil {
		t.Fatalf("AssembleFailureDigest: %v", err)
	}
	if len(d.ErrorLines) != 1 || d.ErrorLines[0] != "first error" {
		t.Fatalf("ErrorLines = %v, want [first error]", d.ErrorLines)
	}
}
