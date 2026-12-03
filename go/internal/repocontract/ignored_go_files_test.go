package repocontract

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/build/constraint"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

//go:embed ignored_go_files_allowlist.json
var ignoredGoFilesAllowlistJSON []byte

var ignoredGoFilesRoot = flag.String("ignoredgofiles.root", "../..", "module root for IgnoredGoFiles guard")

type ignoredGoFileAllowlistEntry struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

func loadIgnoredGoFilesAllowlist(raw []byte) (map[string]string, error) {
	var entries []ignoredGoFileAllowlistEntry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	allowlist := make(map[string]string, len(entries))
	for _, entry := range entries {
		p := path.Clean(filepath.ToSlash(strings.TrimSpace(entry.Path)))
		if p == "." || p == "" {
			return nil, fmt.Errorf("allowlist entry has empty path")
		}
		if strings.TrimSpace(entry.Reason) == "" {
			return nil, fmt.Errorf("allowlist entry %q has empty reason", p)
		}
		if _, exists := allowlist[p]; exists {
			return nil, fmt.Errorf("duplicate allowlist entry %q", p)
		}
		allowlist[p] = entry.Reason
	}
	return allowlist, nil
}

func envWithoutVar(environ []string, name string) []string {
	prefix := name + "="
	out := make([]string, 0, len(environ)+1)
	for _, kv := range environ {
		if !strings.HasPrefix(kv, prefix) {
			out = append(out, kv)
		}
	}
	return append(out, prefix)
}

func hasGoBuildLine(src []byte) bool {
	scanner := bufio.NewScanner(bytes.NewReader(src))
	inBlockComment := false
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		for line != "" {
			if inBlockComment {
				_, after, ok := strings.Cut(line, "*/")
				if !ok {
					line = ""
					continue
				}
				inBlockComment = false
				line = strings.TrimSpace(after)
				continue
			}
			if constraint.IsGoBuild(line) {
				return true
			}
			if line == "" || strings.HasPrefix(line, "//") {
				line = ""
				continue
			}
			if strings.HasPrefix(line, "/*") {
				_, after, ok := strings.Cut(line[2:], "*/")
				if !ok {
					inBlockComment = true
					line = ""
					continue
				}
				line = strings.TrimSpace(after)
				continue
			}
			return false
		}
	}
	return false
}

type listedPackage struct {
	Dir            string   `json:"Dir"`
	IgnoredGoFiles []string `json:"IgnoredGoFiles"`
}

func evalPath(p string) string {
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		return p
	}
	return resolved
}

func untaggedIgnoredGoFiles(root string, allowlist map[string]string) ([]string, error) {
	cmd := exec.Command("go", "list", "-json", "./...")
	cmd.Dir = root
	cmd.Env = envWithoutVar(os.Environ(), "GOFLAGS")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list -json ./... in %s failed: %w\n%s", root, err, stderr.String())
	}

	evalRoot := evalPath(root)
	dec := json.NewDecoder(&stdout)
	var offenders []string
	for {
		var pkg listedPackage
		if err := dec.Decode(&pkg); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("decode go list output: %w", err)
		}
		if len(pkg.IgnoredGoFiles) == 0 {
			continue
		}
		relDir, err := filepath.Rel(evalRoot, evalPath(pkg.Dir))
		if err != nil {
			return nil, err
		}
		slashDir := filepath.ToSlash(relDir)
		for _, name := range pkg.IgnoredGoFiles {
			src, err := os.ReadFile(filepath.Join(pkg.Dir, name))
			if err != nil {
				return nil, err
			}
			if hasGoBuildLine(src) {
				continue
			}
			relPath := path.Join(slashDir, name)
			if _, ok := allowlist[relPath]; ok {
				continue
			}
			offenders = append(offenders, relPath)
		}
	}
	slices.Sort(offenders)
	return offenders, nil
}

func TestIgnoredGoFilesCarryABuildTagOrAllowlistReason(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs(*ignoredGoFilesRoot)
	if err != nil {
		t.Fatal(err)
	}
	allowlist, err := loadIgnoredGoFilesAllowlist(ignoredGoFilesAllowlistJSON)
	if err != nil {
		t.Fatal(err)
	}
	offenders, err := untaggedIgnoredGoFiles(root, allowlist)
	if err != nil {
		t.Fatal(err)
	}
	for _, offender := range offenders {
		t.Errorf("%s is in go list IgnoredGoFiles without a //go:build line or an allowlist entry with reason (a GOOS/GOARCH filename suffix silently drops the file from compilation)", offender)
	}
}

func TestAllowlistEntries_AllHavePathsAndReasonsAndCoverBothOS(t *testing.T) {
	t.Parallel()
	allowlist, err := loadIgnoredGoFilesAllowlist(ignoredGoFilesAllowlistJSON)
	if err != nil {
		t.Fatalf("loadIgnoredGoFilesAllowlist: %v", err)
	}
	for _, want := range []string{
		"cmd/evolve/cmd_loop_detach_sid_linux_test.go",
		"cmd/evolve/cmd_loop_detach_sid_darwin_test.go",
		"internal/term/term_linux.go",
		"internal/term/term_darwin.go",
	} {
		if allowlist[want] == "" {
			t.Errorf("allowlist missing %q with non-empty reason", want)
		}
	}
	if _, err := loadIgnoredGoFilesAllowlist([]byte(`[{"path":"x_linux.go","reason":""}]`)); err == nil {
		t.Error("expected error for allowlist entry with empty reason")
	}
	if _, err := loadIgnoredGoFilesAllowlist([]byte(`[{"path":"","reason":"r"}]`)); err == nil {
		t.Error("expected error for allowlist entry with empty path")
	}
	if _, err := loadIgnoredGoFilesAllowlist([]byte(`[{"path":"a.go","reason":"r1"},{"path":"a.go","reason":"r2"}]`)); err == nil {
		t.Error("expected error for duplicate allowlist entry")
	}
}

func TestHasGoBuildLine_ChecksHeaderBeforePackage(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		src  string
		want bool
	}{
		{"build line at top", "//go:build arm\n\npackage foo\n", true},
		{"build line after comment", "// header\n//go:build wasm\npackage foo\n", true},
		{"build line after block comment", "/* header\n*/\n//go:build ignore\npackage main\n", true},
		{"untagged file", "package foo\n", false},
		{"build line after package", "package foo\n//go:build arm\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := hasGoBuildLine([]byte(tc.src)); got != tc.want {
				t.Errorf("hasGoBuildLine(%q) = %v, want %v", tc.src, got, tc.want)
			}
		})
	}
}
