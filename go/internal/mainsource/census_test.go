package mainsource

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var (
	readerPattern = regexp.MustCompile(`gitexec\.RemoteMain|FetchOriginBranch\(|FetchMainArgs\(|"origin/|refs/remotes/origin|OriginMainRef|originMainRef\(|ls-remote|"fetch"|"pull"`)
	writerPattern = regexp.MustCompile(`"push"|"gh"|GHIn\(`)
	doorPattern   = regexp.MustCompile(`ship\.New\(|ship\.Run\b|NewWithDefaultRunner|registry\.Register\(string\(core\.PhaseShip\)|registry\.For\(|ResolveRunner\(`)
)

const goRoot = "../.."

func censusSkips(rel string) bool {
	return strings.HasSuffix(rel, "_test.go") ||
		strings.HasPrefix(rel, "internal/gitexec/") ||
		strings.Contains(rel, "/shiptest/") ||
		strings.Contains(rel, "/testdata/")
}

func scanGo(t *testing.T, pattern *regexp.Regexp) map[string]int {
	t.Helper()
	found := map[string]int{}
	err := filepath.WalkDir(goRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(goRoot, path)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() || !strings.HasSuffix(rel, ".go") || censusSkips(rel) {
			return nil
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		hits := 0
		for _, line := range strings.Split(string(body), "\n") {
			if pattern.MatchString(line) {
				hits++
			}
		}
		if hits > 0 {
			found[rel] = hits
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func censusProblems(name string, found map[string]int, rows map[string]censusRow, dispositions []string) []string {
	var problems []string
	for file, hits := range found {
		row, ok := rows[file]
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf("%s census: %s has %d hits and no row; add a row with a disposition", name, file, hits))
		case row.hits != hits:
			problems = append(problems, fmt.Sprintf("%s census: %s has %d hits, the row says %d; change the row or move the file to the resolver", name, file, hits, row.hits))
		}
	}
	for file, row := range rows {
		if _, ok := found[file]; !ok {
			problems = append(problems, fmt.Sprintf("%s census: the row of %s has no hit; delete the stale row", name, file))
		}
		if !slices.Contains(dispositions, row.disposition) {
			problems = append(problems, fmt.Sprintf("%s census: %s has the unknown disposition %q", name, file, row.disposition))
		}
	}
	return problems
}

func checkCensus(t *testing.T, name string, found map[string]int, rows map[string]censusRow, dispositions []string) {
	t.Helper()
	for _, problem := range censusProblems(name, found, rows, dispositions) {
		t.Error(problem)
	}
}

func testFuncExists(t *testing.T, name string) bool {
	t.Helper()
	needle := "func " + name + "("
	exists := false
	_ = filepath.WalkDir(goRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || exists || !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		body, readErr := os.ReadFile(path)
		exists = readErr == nil && strings.Contains(string(body), needle)
		return nil
	})
	return exists
}

func TestEveryOriginReaderHasADisposition(t *testing.T) {
	t.Parallel()
	found := scanGo(t, readerPattern)

	checkCensus(t, "reader", found, readerRows, readerDispositions)

	s3 := 0
	for file, row := range readerRows {
		if strings.HasPrefix(row.disposition, "S3") {
			s3++
		}
		if row.disposition == "github-path" && !testFuncExists(t, row.proof) {
			t.Errorf("reader census: %s is github-path and names the test %q, which does not exist", file, row.proof)
		}
	}
	if s3 != 0 {
		t.Errorf("reader census: %d rows have an S3 disposition; slice S3e leaves 0", s3)
	}
}

func TestEveryWriterAndDoorHasADisposition(t *testing.T) {
	t.Parallel()

	checkCensus(t, "writer", scanGo(t, writerPattern), writerRows, writerDispositions)
	for file, row := range writerRows {
		if strings.HasPrefix(row.disposition, "S3") {
			t.Errorf("writer census: %s still has the disposition %s; slice S3f leaves 0 (S3-G7)", file, row.disposition)
		}
		if row.disposition == "github-path" && !testFuncExists(t, row.proof) {
			t.Errorf("writer census: %s is github-path and names the test %q, which does not exist", file, row.proof)
		}
	}
	checkCensus(t, "door", scanGo(t, doorPattern), doorRows, doorDispositions)

	doors, names := 0, 0
	for _, row := range doorRows {
		if row.disposition == "door" {
			doors++
		} else {
			names++
		}
	}
	if doors != 7 || names != 3 {
		t.Errorf("door census: %d doors and %d name checks; want 7 and 3", doors, names)
	}
}

func TestCensusReportsAnUnlistedFileAStaleRowAndAChangedCount(t *testing.T) {
	t.Parallel()
	found := map[string]int{"a.go": 1, "b.go": 2}
	rows := map[string]censusRow{"b.go": {1, "gc", ""}, "c.go": {1, "gc", ""}}

	problems := censusProblems("probe", found, rows, []string{"gc"})

	if len(problems) != 3 {
		t.Fatalf("problems = %v; want an unlisted file, a changed count and a stale row", problems)
	}
	if got := censusProblems("probe", map[string]int{"b.go": 1}, map[string]censusRow{"b.go": {1, "gc", ""}}, []string{"gc"}); len(got) != 0 {
		t.Fatalf("a matching census reported %v", got)
	}
	if got := censusProblems("probe", map[string]int{"b.go": 1}, map[string]censusRow{"b.go": {1, "bogus", ""}}, []string{"gc"}); len(got) != 1 {
		t.Fatalf("an unknown disposition reported %v; want one problem", got)
	}
}
