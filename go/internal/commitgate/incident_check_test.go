package commitgate

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
)

const (
	incidentID   = "2026-11-01-sample"
	bundleDir    = "knowledge-base/incidents/" + incidentID
	legacyRecord = "docs/incidents/2020-01-01-old.md"
)

func incidentGate(t *testing.T, files, reviewers string, setup func(root string)) (Options, string) {
	t.Helper()
	root := t.TempDir()
	setup(root)
	o := baseOpts(root, "shasum")
	o.Reviewers = reviewers
	o.Env = os.Environ()
	_, o.Runner = runnerListingF3(files)
	return o, root
}

func captureBundle(t *testing.T, root string) incidentbundle.Entry {
	t.Helper()
	source := filepath.Join(t.TempDir(), "run.log")
	mustWrite(t, source, "ERROR boom\n")
	entry, err := incidentbundle.Add(root, incidentID, source, 1<<20, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	return entry
}

func bundleFiles(entry incidentbundle.Entry) string {
	return bundleDir + "/manifest.json\n" + bundleDir + "/" + entry.Path
}

func TestRun_ABundleCopyThatNoLongerMatchesItsManifestDigestRefusesTheCommitAndNamesTheRecord(t *testing.T) {
	t.Parallel()
	var entry incidentbundle.Entry
	o, root := incidentGate(t, "", reviewedF3, func(root string) { entry = captureBundle(t, root) })
	files := bundleFiles(entry)
	mustWrite(t, filepath.Join(root, bundleDir, entry.Path), "ERROR tampered\n")
	_, o.Runner = runnerListingF3(files)

	res := o.Run(context.Background())

	log := strings.Join(res.Logs, "\n")
	if res.ExitCode != ExitFail || res.Attestation != nil {
		t.Fatalf("ExitCode = %d, attestation %v; want ExitFail and none (%v)", res.ExitCode, res.Attestation, res.Logs)
	}
	if !strings.Contains(log, incidentID) || !strings.Contains(log, "changed since capture") {
		t.Errorf("logs %q do not name the record and the digest fault", log)
	}
}

func TestRun_ACleanIncidentRecordAndBundlePassAndRecordTheCheck(t *testing.T) {
	t.Parallel()
	var entry incidentbundle.Entry
	o, _ := incidentGate(t, "", reviewedF3, func(root string) {
		entry = captureBundle(t, root)
		mustWrite(t, filepath.Join(root, legacyRecord), "# old\n\nplain prose, digest "+strings.Repeat("a1", 32)+"\n")
	})
	_, o.Runner = runnerListingF3(bundleFiles(entry) + "\n" + legacyRecord)

	res := o.Run(context.Background())

	if res.ExitCode != ExitPass || !slices.Contains(res.ChecksPassed, "incident:check") {
		t.Fatalf("ExitCode = %d, checks %v, logs %v", res.ExitCode, res.ChecksPassed, res.Logs)
	}
}

func TestRun_AChangeOutsideTheIncidentDirectoriesRunsNoIncidentCheck(t *testing.T) {
	t.Parallel()
	var entry incidentbundle.Entry
	o, root := incidentGate(t, "README.md", "docs-review", func(root string) {
		entry = captureBundle(t, root)
		mustWrite(t, filepath.Join(root, "README.md"), "x\n")
	})
	mustWrite(t, filepath.Join(root, bundleDir, entry.Path), "ERROR tampered\n")

	res := o.Run(context.Background())

	if res.ExitCode != ExitPass || slices.Contains(res.ChecksPassed, "incident:check") {
		t.Fatalf("ExitCode = %d, checks %v; an unrelated change must not run the incident check", res.ExitCode, res.ChecksPassed)
	}
}

func TestRun_ADeletedIncidentFileIsNotScanned(t *testing.T) {
	t.Parallel()
	o, _ := incidentGate(t, legacyRecord, "docs-review", func(string) {})

	res := o.Run(context.Background())

	if res.ExitCode != ExitPass || !slices.Contains(res.ChecksPassed, "incident:check") {
		t.Fatalf("ExitCode = %d, checks %v, logs %v", res.ExitCode, res.ChecksPassed, res.Logs)
	}
}

func TestRun_AnInvalidIncidentRecordRefusesTheCommitAndNamesIt(t *testing.T) {
	t.Parallel()
	const rec = "docs/incidents/2026-11-02-bad.md"
	o, _ := incidentGate(t, rec, "docs-review", func(root string) {
		mustWrite(t, filepath.Join(root, rec), "---\nid: 2026-11-02-bad\n---\n\nbody\n")
	})

	res := o.Run(context.Background())

	if res.ExitCode != ExitFail || !strings.Contains(strings.Join(res.Logs, "\n"), "2026-11-02-bad: ") {
		t.Fatalf("ExitCode = %d, logs %v", res.ExitCode, res.Logs)
	}
}

func TestRun_AnIncidentRecordWithADanglingLinkRefusesTheCommitWithTheCheckFault(t *testing.T) {
	t.Parallel()
	o, _ := incidentGate(t, "docs/incidents/notes.txt", reviewedF3, func(root string) {
		mustWrite(t, filepath.Join(root, "docs", "incidents", "notes.txt"), "x\n")
		link := filepath.Join(root, "docs", "incidents", "2026-11-01-dangling.md")
		if err := os.Symlink(filepath.Join(root, "missing.md"), link); err != nil {
			t.Fatal(err)
		}
	})

	res := o.Run(context.Background())

	if res.ExitCode != ExitFail || !strings.Contains(strings.Join(res.Logs, "\n"), "incident check: ") || res.Attestation != nil {
		t.Fatalf("ExitCode = %d, logs %v; want ExitFail naming the check fault", res.ExitCode, res.Logs)
	}
}

func TestFlattenProblems_ListsEveryProblemInIdOrder(t *testing.T) {
	t.Parallel()
	byID := map[string][]string{"b": {"z"}, "a": {"y"}, "c": {"x"}, "d": {"w"}, "e": {"v"}}
	want := []string{"a: y", "b: z", "c: x", "d: w", "e: v"}

	for range 20 {
		if got := flattenProblems(byID); !slices.Equal(got, want) {
			t.Fatalf("flattenProblems = %v; want %v", got, want)
		}
	}
}

func TestRun_AMalformedBundleManifestRefusesTheCommitWithTheFault(t *testing.T) {
	t.Parallel()
	const manifest = bundleDir + "/manifest.json"
	o, _ := incidentGate(t, manifest, reviewedF3, func(root string) {
		mustWrite(t, filepath.Join(root, manifest), "{not json")
	})

	res := o.Run(context.Background())

	if res.ExitCode != ExitFail || !strings.Contains(strings.Join(res.Logs, "\n"), "incident check:") {
		t.Fatalf("ExitCode = %d, logs %v; want ExitFail naming the check fault", res.ExitCode, res.Logs)
	}
}
