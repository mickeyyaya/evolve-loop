package repocontract

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const durableACSDir = "acs/regression"

func untaggedACSTestsOutsideTheDurableTier(moduleRoot string) ([]string, error) {
	var stray []string
	acsRoot := filepath.Join(moduleRoot, "acs")
	err := filepath.WalkDir(acsRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return walkErr
		}
		rel, err := filepath.Rel(moduleRoot, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, durableACSDir+"/") {
			return nil
		}
		tagged, err := hasBuildConstraint(path)
		if err == nil && !tagged {
			stray = append(stray, rel)
		}
		return err
	})
	slices.Sort(stray)
	return stray, err
}

func hasBuildConstraint(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "//go:build") {
			return true, nil
		}
		if strings.HasPrefix(line, "package ") {
			return false, nil
		}
	}
	return false, scanner.Err()
}

func TestEveryUntaggedACSTestIsInTheDurableTier(t *testing.T) {
	t.Parallel()

	stray, err := untaggedACSTestsOutsideTheDurableTier(realModuleRoot(t))

	if err != nil || len(stray) != 0 {
		t.Fatalf("untagged ACS tests outside %s = %v, %v; no tier runs them, so move each into the durable tier or give it a build tag", durableACSDir, stray, err)
	}
}

func TestUntaggedACSTestScanNamesAFileThatNoTierRuns(t *testing.T) {
	t.Parallel()
	root := fixtureRoot(t, map[string]string{
		"acs/regression/ok/ok_test.go": "package ok\n",
		"acs/cycle9/tagged_test.go":    "//go:build acs\n\npackage cycle9\n",
		"acs/cycle9/bare_test.go":      "// a note\n\npackage cycle9\n",
		"acs/redteam/bare_test.go":     "package redteam\n",
	})

	stray, err := untaggedACSTestsOutsideTheDurableTier(root)

	want := []string{"acs/cycle9/bare_test.go", "acs/redteam/bare_test.go"}
	if err != nil || !slices.Equal(stray, want) {
		t.Fatalf("scan = %v, %v; want %v", stray, err, want)
	}
}
