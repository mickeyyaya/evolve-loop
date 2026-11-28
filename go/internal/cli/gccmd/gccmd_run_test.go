package gccmd

import (
	"bytes"
	"strings"
	"testing"
)

const (
	gcUsageHeader      = "Usage of evolve gc:"
	gcCheckUsageHeader = "Usage of evolve gc check:"
)

func TestGcCmdRun(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantStderr []string
	}{
		{
			name:       "an undefined flag is a usage error that names the flag and prints the gc usage",
			args:       []string{"--bogus"},
			wantCode:   10,
			wantStderr: []string{"flag provided but not defined: -bogus", gcUsageHeader, "-dry-run", "-lease-wait duration"},
		},
		{
			name:       "help prints the gc usage and exits with the usage code",
			args:       []string{"--help"},
			wantCode:   10,
			wantStderr: []string{gcUsageHeader, "-project-root dir", "-only scope"},
		},
		{
			name:       "an unknown only scope is refused and the valid scopes are listed",
			args:       []string{"--only", "nonsense"},
			wantCode:   10,
			wantStderr: []string{`evolve gc: unknown --only scope "nonsense" (valid: cache, salvage)`},
		},
		{
			name:       "a mutating run without a project root is refused before any sweep",
			args:       nil,
			wantCode:   1,
			wantStderr: []string{"evolve gc: mutating run refused: --project-root must be explicitly set"},
		},
		{
			name:       "a scoped mutating run without a project root is refused the same way",
			args:       []string{"--only", "cache"},
			wantCode:   1,
			wantStderr: []string{"evolve gc: mutating run refused: --project-root must be explicitly set"},
		},
		{
			name:       "check refuses an operand",
			args:       []string{"check", "extra"},
			wantCode:   10,
			wantStderr: []string{`evolve gc check: unexpected argument "extra"`},
		},
		{
			name:       "check with an undefined flag prints the check usage",
			args:       []string{"check", "--bogus"},
			wantCode:   10,
			wantStderr: []string{"flag provided but not defined: -bogus", gcCheckUsageHeader, "-project-root dir"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := Run(c.args, strings.NewReader(""), &out, &errb, Deps{})
			stdout, stderr := out.String(), errb.String()
			if code != c.wantCode {
				t.Fatalf("exit code = %d, want %d\nstdout: %s\nstderr: %s", code, c.wantCode, stdout, stderr)
			}
			for _, want := range c.wantStderr {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr lacks %q:\n%s", want, stderr)
				}
			}
			if stdout != "" {
				t.Errorf("a refused run wrote to stdout:\n%s", stdout)
			}
		})
	}
}
