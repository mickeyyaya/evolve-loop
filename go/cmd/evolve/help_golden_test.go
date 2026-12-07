package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const helpGoldenPath = "testdata/help_golden.txt"

func renderHelpGolden(t *testing.T) string {
	t.Helper()
	var out bytes.Buffer
	runHelp(nil, strings.NewReader(""), &out, &out)
	names := make([]string, 0, len(commands))
	for _, c := range commands {
		names = append(names, c.Name)
	}
	sort.Strings(names)
	for _, name := range names {
		c := lookupCommand(name)
		if c == nil {
			t.Fatalf("lookupCommand(%q) = nil for a verb listed in commands", name)
		}
		var help bytes.Buffer
		if rc := c.Run([]string{"--help"}, strings.NewReader(""), &help, &help); rc != 0 {
			t.Fatalf("%s --help exit = %d", name, rc)
		}
		fmt.Fprintf(&out, "\n=== verb %s ===\n%s", name, help.String())
		aliases := append([]string(nil), c.Aliases...)
		sort.Strings(aliases)
		for _, alias := range aliases {
			resolved := lookupCommand(alias)
			if resolved == nil {
				t.Fatalf("lookupCommand(%q) = nil for an alias of %s", alias, name)
			}
			fmt.Fprintf(&out, "alias %s -> %s\n", alias, resolved.Name)
		}
	}
	return out.String()
}

func TestHelpOutputIsUnchangedWhenVerbsRegisterThemselves(t *testing.T) {
	want, err := os.ReadFile(filepath.FromSlash(helpGoldenPath))
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	got := renderHelpGolden(t)
	if got != string(want) {
		gotLines, wantLines := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for i := 0; i < len(gotLines) && i < len(wantLines); i++ {
			if gotLines[i] != wantLines[i] {
				t.Fatalf("help output differs from %s at line %d:\n got: %q\nwant: %q", helpGoldenPath, i+1, gotLines[i], wantLines[i])
			}
		}
		t.Fatalf("help output differs from %s: got %d lines, want %d lines", helpGoldenPath, len(gotLines), len(wantLines))
	}
}
