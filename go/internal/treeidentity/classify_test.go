package treeidentity_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

func TestClassify_EachRowOfTheClassTable(t *testing.T) {
	cases := []struct {
		name   string
		fields map[string]string
		want   string
	}{
		{"agree", map[string]string{"would_skip": "true", "outcome": "green", "tree_proof": "identical"}, treeidentity.ClassAgree},
		{"kept", map[string]string{"would_skip": "false", "scan_scope": "gap", "tree_proof": "identical", "outcome": "green"}, treeidentity.ClassKept},
		{"caught", map[string]string{"would_skip": "true", "outcome": "red", "resolution": "caught"}, treeidentity.ClassCaught},
		{"noise", map[string]string{"would_skip": "true", "outcome": "red", "resolution": "noise"}, treeidentity.ClassNoise},
		{"base-red", map[string]string{"would_skip": "true", "outcome": "red", "resolution": "base-red"}, treeidentity.ClassBaseRed},
		{"escape", map[string]string{"would_skip": "true", "outcome": "red", "resolution": "unresolved"}, treeidentity.ClassEscape},
		{"an unknown resolution fails closed", map[string]string{"would_skip": "true", "outcome": "red", "resolution": "none"}, treeidentity.ClassEscape},
		{"conflict shared", map[string]string{"would_skip": "false", "tree_proof": "shared-paths", "outcome": "green"}, treeidentity.ClassConflict},
		{"conflict differs", map[string]string{"would_skip": "false", "tree_proof": "tree-differs", "outcome": "red"}, treeidentity.ClassConflict},
		{"false stop", map[string]string{"would_skip": "false", "tree_proof": "error", "outcome": "green"}, treeidentity.ClassFalseStop},
		{"a proof error on a red carry is no false stop", map[string]string{"would_skip": "false", "tree_proof": "error", "outcome": "red"}, treeidentity.ClassOther},
		{"a skipped decision at enforce", map[string]string{"would_skip": "true", "outcome": "skipped"}, treeidentity.ClassOther},
		{"empty fields", nil, treeidentity.ClassOther},
	}
	for _, tc := range cases {
		if got := treeidentity.Classify(tc.fields); got != tc.want {
			t.Errorf("%s: Classify = %q, want %q", tc.name, got, tc.want)
		}
	}
}
