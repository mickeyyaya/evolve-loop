package repocontract

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var modeBitExempt = map[string]bool{
	"internal/bridge/sandbox_terminal.go": true,
	"internal/events/wake/wake.go":        true,
}

func TestNoModeCharDevicePredicateOutsideTerm(t *testing.T) {
	t.Parallel()
	mod, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var offenders []string
	err = filepath.WalkDir(mod, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(mod, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "internal/term" || rel == "acs" || d.Name() == "testdata" || d.Name() == "bin" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") || modeBitExempt[rel] {
			return nil
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(raw), "os.ModeCharDevice") {
			offenders = append(offenders, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(offenders) > 0 {
		t.Errorf("a ModeCharDevice terminal predicate remains outside internal/term (ask term.IsTerminal): %v", offenders)
	}
}
