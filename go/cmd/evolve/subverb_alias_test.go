package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestWithSubverbRouting(t *testing.T) {
	t.Parallel()
	type call struct {
		who  string
		args []string
	}
	cases := []struct {
		name     string
		args     []string
		wantWho  string
		wantArgs []string
		wantOut  string
		wantRC   int
	}{
		{name: "no args falls back", args: nil, wantWho: "fallback", wantRC: 11},
		{name: "other first arg falls back", args: []string{"x", "y"}, wantWho: "fallback", wantArgs: []string{"x", "y"}, wantRC: 11},
		{name: "sub runs with rest", args: []string{"sub", "a", "b"}, wantWho: "run", wantArgs: []string{"a", "b"}, wantRC: 7},
		{name: "sub alone runs with empty rest", args: []string{"sub"}, wantWho: "run", wantArgs: []string{}, wantRC: 7},
		{name: "sub --help prints help", args: []string{"sub", "--help"}, wantOut: "HELP TEXT", wantRC: 0},
		{name: "sub -h prints help", args: []string{"sub", "-h"}, wantOut: "HELP TEXT", wantRC: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got call
			run := func(args []string, _ io.Reader, _, _ io.Writer) int {
				got = call{"run", args}
				return 7
			}
			fallback := func(args []string, _ io.Reader, _, _ io.Writer) int {
				got = call{"fallback", args}
				return 11
			}
			var out, errb bytes.Buffer
			rc := withSubverb("sub", "HELP TEXT", run, fallback)(tc.args, strings.NewReader(""), &out, &errb)
			if rc != tc.wantRC {
				t.Fatalf("rc = %d, want %d", rc, tc.wantRC)
			}
			if got.who != tc.wantWho {
				t.Fatalf("handler = %q, want %q", got.who, tc.wantWho)
			}
			if len(got.args) != len(tc.wantArgs) {
				t.Fatalf("args = %v, want %v", got.args, tc.wantArgs)
			}
			for i := range got.args {
				if got.args[i] != tc.wantArgs[i] {
					t.Fatalf("args = %v, want %v", got.args, tc.wantArgs)
				}
			}
			if out.String() != tc.wantOut {
				t.Fatalf("stdout = %q, want %q", out.String(), tc.wantOut)
			}
		})
	}
}
