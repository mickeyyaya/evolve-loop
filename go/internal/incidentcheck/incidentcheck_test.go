package incidentcheck_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentcheck"
)

const (
	incidentID = "2026-11-01-sample"
	oldRecord  = "docs/incidents/2020-01-01-old.md"
)

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", rel, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func capture(t *testing.T, root string) incidentbundle.Entry {
	t.Helper()
	source := filepath.Join(t.TempDir(), "run.log")
	write(t, filepath.Dir(source), filepath.Base(source), "ERROR boom\n")
	entry, err := incidentbundle.Add(root, incidentID, source, 1<<20, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestRepo_AnEmptyRepositoryHasNoProblem(t *testing.T) {
	t.Parallel()
	report, err := incidentcheck.Repo(t.TempDir())
	if err != nil || len(report.Problems) != 0 || len(report.Legacy) != 0 {
		t.Fatalf("Repo = %+v, %v", report, err)
	}
}

func TestRepo_AnInvalidRecordIsReportedUnderItsId(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, "docs/incidents/2026-11-02-bad.md", "---\nid: 2026-11-02-bad\n---\n\nbody\n")
	report, err := incidentcheck.Repo(root)
	if err != nil || len(report.Problems["2026-11-02-bad"]) == 0 {
		t.Fatalf("Repo = %+v, %v; want a problem under the record id", report, err)
	}
}

func TestRepo_ATamperedBundleCopyIsReportedUnderItsId(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := capture(t, root)
	write(t, root, "knowledge-base/incidents/"+incidentID+"/"+entry.Path, "ERROR tampered\n")
	report, err := incidentcheck.Repo(root)
	if err != nil || !strings.Contains(strings.Join(report.Problems[incidentID], "\n"), "changed since capture") {
		t.Fatalf("Repo = %+v, %v", report, err)
	}
}

func TestRepo_AProblemFromTheBundleAndFromTheRecordKeepBothUnderOneId(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	entry := capture(t, root)
	write(t, root, "knowledge-base/incidents/"+incidentID+"/"+entry.Path, "ERROR tampered\n")
	write(t, root, "docs/incidents/"+incidentID+".md", "---\nid: "+incidentID+"\n---\n\nbody\n")
	report, err := incidentcheck.Repo(root)
	if err != nil || len(report.Problems[incidentID]) < 2 {
		t.Fatalf("Repo = %+v, %v; want the bundle and the record problem", report, err)
	}
}

func TestRepo_ACleanLegacyRecordIsListedAndHasNoProblem(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, oldRecord, "# old\n\nplain prose\n")
	report, err := incidentcheck.Repo(root)
	if err != nil || len(report.Problems) != 0 || !slices.Equal(report.Legacy, []string{"2020-01-01-old"}) {
		t.Fatalf("Repo = %+v, %v", report, err)
	}
}

func TestRepo_AMalformedManifestFailsTheCheck(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, "knowledge-base/incidents/"+incidentID+"/manifest.json", "{not json")
	if _, err := incidentcheck.Repo(root); err == nil {
		t.Fatal("Repo accepted a malformed manifest")
	}
}

func TestRepo_ARecordDirectoryThatIsAFileFailsTheCheck(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, "docs/incidents", "x")
	if _, err := incidentcheck.Repo(root); err == nil {
		t.Fatal("Repo accepted a file in place of the record directory")
	}
}

func TestRepo_ADanglingRecordLinkFailsTheCheck(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, "docs/incidents/keep.txt", "x")
	if err := os.Symlink(filepath.Join(root, "missing.md"), filepath.Join(root, "docs/incidents/2026-11-01-dangling.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := incidentcheck.Repo(root); err == nil {
		t.Fatal("Repo accepted a dangling record link")
	}
}

func TestReport_CarriesTheProblemsOfARecordAndTheLegacyIds(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, root, oldRecord, "# old\n")
	write(t, root, "docs/incidents/2026-11-02-bad.md", "---\nid: 2026-11-02-bad\n---\n\nbody\n")
	var report incidentcheck.Report
	report, err := incidentcheck.Repo(root)
	if err != nil || len(report.Problems["2026-11-02-bad"]) == 0 || !slices.Equal(report.Legacy, []string{"2020-01-01-old"}) {
		t.Fatalf("Repo = %+v, %v", report, err)
	}
}
