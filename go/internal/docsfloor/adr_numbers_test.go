package docsfloor_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"
)

var adrFileName = regexp.MustCompile(`^(\d{4})-.+\.md$`)

func adrFilesByNumber(t *testing.T, dir string) map[string][]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	byNumber := map[string][]string{}
	for _, e := range entries {
		if m := adrFileName.FindStringSubmatch(e.Name()); m != nil {
			byNumber[m[1]] = append(byNumber[m[1]], e.Name())
		}
	}
	return byNumber
}

func sharedADRNumbers(byNumber map[string][]string) []string {
	var shared []string
	for number, files := range byNumber {
		if len(files) > 1 {
			shared = append(shared, number)
		}
	}
	sort.Strings(shared)
	return shared
}

func TestADRNumbersAreUnique_FixtureWithSharedNumberIsDetected(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		"0001-first.md", "0002-second.md", "0002-also-second.md", "README.md", "0003-third.txt",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("# adr\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	shared := sharedADRNumbers(adrFilesByNumber(t, dir))
	if len(shared) != 1 || shared[0] != "0002" {
		t.Fatalf("shared ADR numbers = %v, want [0002]", shared)
	}
}

func TestADRNumbersAreUnique_FixtureWithDistinctNumbersIsClean(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"0001-a.md", "0002-b.md", "0004-c.md"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("# adr\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if shared := sharedADRNumbers(adrFilesByNumber(t, dir)); len(shared) != 0 {
		t.Fatalf("shared ADR numbers = %v, want none", shared)
	}
}

func TestADRNumbersAreUnique_EachNumberOnMainNamesOneFile(t *testing.T) {
	byNumber := adrFilesByNumber(t, filepath.Join("..", "..", "..", "docs", "architecture", "adr"))
	if len(byNumber) == 0 {
		t.Fatal("no NNNN-*.md ADR files found under docs/architecture/adr")
	}
	for _, number := range sharedADRNumbers(byNumber) {
		t.Errorf("ADR-%s names %d files %v; a pointer to it is ambiguous", number, len(byNumber[number]), byNumber[number])
	}
}
