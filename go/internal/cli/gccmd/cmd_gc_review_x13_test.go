package gccmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gctest"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

type x13Reading struct {
	Reading string `json:"reading"`
	Verdict string `json:"verdict"`
}

type x13Row struct {
	Check     string       `json:"check"`
	Row       string       `json:"row"`
	Reading   string       `json:"reading"`
	Threshold string       `json:"threshold"`
	Verdict   string       `json:"verdict"`
	Action    string       `json:"action"`
	Readings  []x13Reading `json:"readings"`
}

type x13Record struct {
	Wave    int      `json:"wave"`
	Verdict string   `json:"verdict"`
	Rows    []x13Row `json:"rows"`
}

var x13FailActions = []string{"retry-apply", "file-item", "console-route"}

func x13Project(t *testing.T, gcBlock string) string {
	t.Helper()
	root, _, _ := gctest.WorktreeEnv(t, "", os.Getenv("PATH"), isolateGCHost)
	gctest.WritePolicy(t, root, gcBlock)
	t.Setenv("TMPDIR", t.TempDir())
	return root
}

func x13CleanProject(t *testing.T, gcBlock string) string {
	t.Helper()
	gctest.IsolateHost(t, os.Getenv("PATH"), isolateGCHost)
	repo := gittest.Fixture(t)
	repo.Git("commit", "-q", "--allow-empty", "-m", "base")
	if err := os.MkdirAll(filepath.Join(repo.Dir, ".evolve", "runs"), 0o755); err != nil {
		t.Fatal(err)
	}
	gctest.WritePolicy(t, repo.Dir, gcBlock)
	t.Setenv("TMPDIR", t.TempDir())
	return repo.Dir
}

func x13CacheDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GOCACHE", dir)
	return dir
}

func x13Write(t *testing.T, path string, size int, mtime time.Time) {
	t.Helper()
	gctest.WriteFile(t, path, strings.Repeat("x", size))
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func x13Free(t *testing.T, free uint64, err error) {
	t.Helper()
	t.Cleanup(SetDiskFreeBytes(func(string) (uint64, error) { return free, err }))
}

func x13Run(t *testing.T, root string, args ...string) (rc int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	rc = runGCWith(append([]string{"review", "--project-root", root}, args...), nil, &out, &errb)
	return rc, out.String(), errb.String()
}

func x13RecordPath(root string, number int) string {
	return filepath.Join(root, ".evolve", "gc-reviews", fmt.Sprintf("wave-%d.json", number))
}

func x13Load(t *testing.T, root string, number int) x13Record {
	t.Helper()
	raw, err := os.ReadFile(x13RecordPath(root, number))
	if err != nil {
		t.Fatalf("the review wrote no record: %v", err)
	}
	var rec x13Record
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("the record is not JSON: %v\n%s", err, raw)
	}
	if rec.Wave != number {
		t.Errorf("record wave = %d, want %d", rec.Wave, number)
	}
	x13RowInvariants(t, rec)
	return rec
}

func x13RowInvariants(t *testing.T, rec x13Record) {
	t.Helper()
	if len(rec.Rows) == 0 {
		t.Fatal("the record holds no row")
	}
	wantVerdict := "PASS"
	for _, r := range rec.Rows {
		if r.Check == "" || r.Row == "" || r.Reading == "" || r.Threshold == "" {
			t.Errorf("row %+v must name its check, row, reading and threshold", r)
		}
		switch r.Verdict {
		case "FAIL":
			wantVerdict = "FAIL"
			if !slices.Contains(x13FailActions, r.Action) {
				t.Errorf("FAIL row %s/%s has action %q, want one of %v", r.Check, r.Row, r.Action, x13FailActions)
			}
		case "PASS", "SHADOW":
			if r.Action != "none" {
				t.Errorf("%s row %s/%s has action %q, want none", r.Verdict, r.Check, r.Row, r.Action)
			}
		default:
			t.Errorf("row %s/%s has verdict %q, want PASS, FAIL or SHADOW", r.Check, r.Row, r.Verdict)
		}
	}
	if rec.Verdict != wantVerdict {
		t.Errorf("record verdict = %q, want %q from its rows", rec.Verdict, wantVerdict)
	}
}

func x13Rows(rec x13Record, check, row string) []x13Row {
	var out []x13Row
	for _, r := range rec.Rows {
		if r.Check == check && (row == "" || r.Row == row) {
			out = append(out, r)
		}
	}
	return out
}

func x13OneRow(t *testing.T, rec x13Record, check, row string) x13Row {
	t.Helper()
	rows := x13Rows(rec, check, row)
	if len(rows) != 1 {
		t.Fatalf("record holds %d rows for %s/%s, want 1: %+v", len(rows), check, row, rec.Rows)
	}
	return rows[0]
}

func x13ReviewSignals(t *testing.T, root string) []signalcenter.Event {
	t.Helper()
	chunk, err := signalcenter.ReadStream(filepath.Join(root, ".evolve", signalcenter.StreamFileName), 0)
	if err != nil {
		t.Fatalf("read the project signal stream: %v", err)
	}
	var got []signalcenter.Event
	for _, e := range chunk.Events {
		if strings.HasPrefix(string(e.Code), "GC_REVIEW_") {
			got = append(got, e)
		}
	}
	return got
}

func x13StrayCache(t *testing.T) {
	t.Helper()
	dir := x13CacheDir(t)
	x13Write(t, filepath.Join(dir, "0a", "0a1b2c-a"), 4_000_000, time.Now())
	x13Write(t, filepath.Join(dir, "stray.bin"), 4_600_000, time.Now())
}

func TestX13Review_TheCacheCounterRowFailsWhenAllocatedBytesOutrunWhatTheTrimCounts(t *testing.T) {
	root := x13Project(t, `{"review":{"cache_counter_tolerance_pct":10}}`)
	x13StrayCache(t)
	x13Free(t, 500_000_000_000, nil)

	rc, _, errOut := x13Run(t, root, "--wave", "3")

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errOut)
	}
	rec := x13Load(t, root, 3)
	if got := x13OneRow(t, rec, "gocache", "counter"); got.Verdict != "FAIL" {
		t.Errorf("counter row = %+v, want FAIL: the cache holds twice the bytes the trim counts", got)
	}
	if got := x13OneRow(t, rec, "gocache", "size"); got.Verdict != "PASS" {
		t.Errorf("size row = %+v, want PASS: 8.6 MB is far under the default cap", got)
	}
	if rec.Verdict != "FAIL" {
		t.Errorf("record verdict = %q, want FAIL", rec.Verdict)
	}
}

func TestX13Review_ManyFilesUnderOneBlockPassTheCacheRowsAndStayOnDisk(t *testing.T) {
	root := x13Project(t, `{"review":{"cache_counter_tolerance_pct":10}}`)
	dir := x13CacheDir(t)
	for i := range 600 {
		shard := fmt.Sprintf("%02x", i%16)
		x13Write(t, filepath.Join(dir, shard, fmt.Sprintf("%s%04x-a", shard, i)), 100, time.Now())
	}
	x13Free(t, 500_000_000_000, nil)

	rc, _, errOut := x13Run(t, root, "--wave", "4")

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errOut)
	}
	rec := x13Load(t, root, 4)
	for _, row := range []string{"size", "counter", "items"} {
		if got := x13OneRow(t, rec, "gocache", row); got.Verdict != "PASS" || got.Action != "none" || len(got.Readings) != 0 {
			t.Errorf("gocache/%s = %+v, want PASS with action none and one reading: the trim counter and the sizer both count allocated blocks", row, got)
		}
	}
	files := 0
	if err := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files++
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if files != 600 {
		t.Errorf("the review left %d cache files, want 600: a PASS row runs no apply", files)
	}
}

func TestX13Review_TheCounterToleranceComesFromThePolicy(t *testing.T) {
	root := x13Project(t, `{"review":{"cache_counter_tolerance_pct":1000000}}`)
	x13StrayCache(t)
	x13Free(t, 500_000_000_000, nil)

	rc, _, errOut := x13Run(t, root, "--wave", "5")

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errOut)
	}
	rec := x13Load(t, root, 5)
	if got := x13OneRow(t, rec, "gocache", "counter"); got.Verdict != "PASS" {
		t.Errorf("counter row = %+v, want PASS under gc.review.cache_counter_tolerance_pct 1000000", got)
	}
}

func TestX13Review_FreeDiskUnderTheWarnLevelFailsTheDiskRowsAndEachFailNamesAnAction(t *testing.T) {
	root := x13Project(t, `{"disk_floor_gb":1,"disk_warn_gb":20}`)
	x13CacheDir(t)
	x13Free(t, 5_000_000_000, nil)

	rc, _, errOut := x13Run(t, root, "--wave", "6")

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errOut)
	}
	rec := x13Load(t, root, 6)
	rows := x13Rows(rec, "disk", "")
	if len(rows) == 0 {
		t.Fatalf("record holds no disk row: %+v", rec.Rows)
	}
	for _, r := range rows {
		if r.Verdict != "FAIL" || r.Action == "retry-apply" {
			t.Errorf("disk row %+v, want FAIL with a file-item or console-route action: free space is not a thing apply can restore", r)
		}
	}
}

func TestX13Review_FreeDiskOverTheWarnLevelPassesTheDiskRows(t *testing.T) {
	root := x13Project(t, `{"disk_floor_gb":1,"disk_warn_gb":20}`)
	x13CacheDir(t)
	x13Free(t, 500_000_000_000, nil)

	rc, _, errOut := x13Run(t, root, "--wave", "6")

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errOut)
	}
	rec := x13Load(t, root, 6)
	rows := x13Rows(rec, "disk", "")
	if len(rows) == 0 {
		t.Fatalf("record holds no disk row: %+v", rec.Rows)
	}
	for _, r := range rows {
		if r.Verdict != "PASS" {
			t.Errorf("disk row %+v, want PASS", r)
		}
	}
}

func TestX13Review_AnUnreadableDiskStillExitsZeroAndRecordsAFailRow(t *testing.T) {
	root := x13Project(t, `{"disk_floor_gb":1,"disk_warn_gb":20}`)
	x13CacheDir(t)
	x13Free(t, 0, errors.New("statfs: input/output error"))

	rc, _, errOut := x13Run(t, root, "--wave", "8")

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s, want 0: the review is advisory", rc, errOut)
	}
	rec := x13Load(t, root, 8)
	rows := x13Rows(rec, "disk", "")
	if len(rows) == 0 {
		t.Fatalf("record holds no disk row: %+v", rec.Rows)
	}
	for _, r := range rows {
		if r.Verdict != "FAIL" || !strings.Contains(strings.ToLower(r.Reading), "unreadable") {
			t.Errorf("disk row %+v, want FAIL with a reading that says unreadable", r)
		}
	}
}

func TestX13Review_AFailRowRunsItsApplyOnceMoreAndTheRecordHoldsBothReadings(t *testing.T) {
	root := x13Project(t, `{"go_cache_ttl_hours":24}`)
	dir := x13CacheDir(t)
	var aged []string
	for i := range 5 {
		p := filepath.Join(dir, "0a", fmt.Sprintf("0a00%02x-a", i))
		x13Write(t, p, 1000, time.Now().Add(-10*24*time.Hour))
		aged = append(aged, p)
	}
	x13Free(t, 500_000_000_000, nil)

	rc, _, errOut := x13Run(t, root, "--wave", "9")

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errOut)
	}
	rec := x13Load(t, root, 9)
	row := x13OneRow(t, rec, "gocache", "items")
	if row.Verdict != "FAIL" || row.Action != "retry-apply" || len(row.Readings) != 2 {
		t.Fatalf("gocache/items = %+v, want FAIL, retry-apply and two readings", row)
	}
	if row.Readings[0].Verdict != "FAIL" || row.Readings[1].Verdict != "PASS" || row.Readings[0].Reading == row.Readings[1].Reading {
		t.Errorf("readings = %+v, want the read before the apply (FAIL) and the read after it (PASS), told apart", row.Readings)
	}
	for _, p := range aged {
		if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s survived the retry-apply (err=%v)", p, err)
		}
	}
}

func TestX13Review_AFailVerdictExitsZeroAndACheckWithoutRetryRoutesToTheConsole(t *testing.T) {
	root := x13Project(t, `{"runs":{"keep_full":1,"delete_after_days":1}}`)
	x13CacheDir(t)
	x13Free(t, 500_000_000_000, nil)
	dirs := gctest.AgedRunDirs(t, root, 3)

	rc, _, errOut := x13Run(t, root, "--wave", "10")

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s, want 0 on a FAIL verdict", rc, errOut)
	}
	rec := x13Load(t, root, 10)
	row := x13OneRow(t, rec, "rundirs", "items")
	if row.Verdict != "FAIL" || row.Action != "console-route" || len(row.Readings) != 0 {
		t.Errorf("rundirs/items = %+v, want FAIL routed to the console with no second reading: the check has no retry", row)
	}
	if rec.Verdict != "FAIL" {
		t.Errorf("record verdict = %q, want FAIL", rec.Verdict)
	}
	for _, d := range dirs {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("run dir %s is gone (%v): a console-route row never runs apply", d, err)
		}
	}
}

func TestX13Review_TheRunWritesTheWaveRecordAndExactlyOneSignal(t *testing.T) {
	root := x13Project(t, `{"runs":{"keep_full":1,"delete_after_days":1}}`)
	x13CacheDir(t)
	x13Free(t, 500_000_000_000, nil)
	gctest.AgedRunDirs(t, root, 3)

	rc, _, errOut := x13Run(t, root, "--wave", "7")

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errOut)
	}
	rec := x13Load(t, root, 7)
	signals := x13ReviewSignals(t, root)
	if len(signals) != 1 {
		t.Fatalf("GC_REVIEW signals = %d, want 1: %+v", len(signals), signals)
	}
	if want := "GC_REVIEW_" + rec.Verdict; string(signals[0].Code) != want {
		t.Errorf("signal code = %q, want %q", signals[0].Code, want)
	}
}

func TestX13Review_ACleanProjectPassesEveryRowAndEmitsOneGCReviewPassSignal(t *testing.T) {
	root := x13CleanProject(t, `{"disk_floor_gb":1,"disk_warn_gb":20}`)
	x13CacheDir(t)
	x13Free(t, 500_000_000_000, nil)

	rc, _, errOut := x13Run(t, root, "--wave", "12")

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errOut)
	}
	rec := x13Load(t, root, 12)
	if rec.Verdict != "PASS" {
		t.Errorf("a project with nothing to release got %+v, want PASS", rec)
	}
	for _, check := range []string{"worktrees", "temp", "branches", "rundirs", "processes", "gocache", "disk"} {
		if len(x13Rows(rec, check, "")) == 0 {
			t.Errorf("the record holds no row for the check %s", check)
		}
	}
	signals := x13ReviewSignals(t, root)
	if len(signals) != 1 || signals[0].Code != "GC_REVIEW_PASS" {
		t.Errorf("signals = %+v, want exactly one GC_REVIEW_PASS", signals)
	}
}

func TestX13Review_TheWaveNumberIsTheLastRecordedWaveAndTheFlagOverridesIt(t *testing.T) {
	root := x13CleanProject(t, `{"disk_floor_gb":1,"disk_warn_gb":20}`)
	x13CacheDir(t)
	x13Free(t, 500_000_000_000, nil)
	store := wave.NewStore(filepath.Join(root, ".evolve"))
	for _, n := range []int{184, 185} {
		if err := store.Save(wave.Record{Number: n, RunID: fmt.Sprintf("run-%d", n), StartedAt: time.Now().Add(-48 * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}

	if rc, _, errOut := x13Run(t, root); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errOut)
	}
	x13Load(t, root, 185)
	for _, other := range []int{184, 186} {
		if _, err := os.Stat(x13RecordPath(root, other)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("wave-%d.json exists (err=%v): the wave that ends is the last recorded one, 185", other, err)
		}
	}

	if rc, _, errOut := x13Run(t, root, "--wave", "190"); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errOut)
	}
	x13Load(t, root, 190)
}

func TestX13Review_TheVerbPrintsEachRowAndTheJsonFlagPrintsTheRecord(t *testing.T) {
	root := x13Project(t, `{"runs":{"keep_full":1,"delete_after_days":1}}`)
	x13CacheDir(t)
	x13Free(t, 500_000_000_000, nil)
	gctest.AgedRunDirs(t, root, 3)

	rc, text, errOut := x13Run(t, root, "--wave", "13")

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errOut)
	}
	rec := x13Load(t, root, 13)
	for _, r := range rec.Rows {
		for _, part := range []string{r.Reading, r.Threshold, r.Verdict, r.Action} {
			if !strings.Contains(text, part) {
				t.Errorf("the text report misses %q of row %s/%s:\n%s", part, r.Check, r.Row, text)
			}
		}
	}

	rc, raw, errOut := x13Run(t, root, "--wave", "13", "--json")

	if rc != 0 {
		t.Fatalf("--json rc=%d stderr=%s", rc, errOut)
	}
	var printed x13Record
	if err := json.Unmarshal([]byte(raw), &printed); err != nil {
		t.Fatalf("--json printed no record: %v\n%s", err, raw)
	}
	if printed.Wave != 13 || printed.Verdict != rec.Verdict || len(printed.Rows) != len(rec.Rows) {
		t.Errorf("--json printed %+v, want the record of wave 13 (%d rows, verdict %s)", printed, len(rec.Rows), rec.Verdict)
	}
}

func TestX13Review_AShadowStageCheckWithPlannedItemsGetsShadowAndAnEnforcedOneFails(t *testing.T) {
	w := newWorldX11(t)
	t.Setenv("TMPDIR", t.TempDir())
	x13CacheDir(t)
	x13Free(t, 500_000_000_000, nil)
	w.standard(false)
	w.publish()
	planned := 0
	for _, it := range w.plan().Checks[0].Items {
		if itemDeletesX11(it) {
			planned++
		}
	}
	if planned == 0 {
		t.Fatal("the world plans no branch delete")
	}

	rc, _, errOut := w.run("review", "--wave", "3")

	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errOut)
	}
	rec := x13Load(t, filepath.Dir(w.evolveDir), 3)
	row := x13OneRow(t, rec, "branches", "items")
	if row.Verdict != "SHADOW" || row.Action != "none" || !strings.Contains(row.Reading, strconv.Itoa(planned)) {
		t.Errorf("branches/items = %+v, want SHADOW, action none and the planned count %d in the reading", row, planned)
	}

	w.setPolicy(nil, true)
	rc, _, errOut = w.run("review", "--wave", "4")

	if rc != 0 {
		t.Fatalf("enforce rc=%d stderr=%s", rc, errOut)
	}
	row = x13OneRow(t, x13Load(t, filepath.Dir(w.evolveDir), 4), "branches", "items")
	if row.Verdict != "FAIL" || row.Action != "console-route" || len(row.Readings) != 0 {
		t.Errorf("enforced branches/items = %+v, want FAIL routed to the console without a retry", row)
	}
	if !w.localExists("console/merged") {
		t.Error("console/merged is gone: a console-route row never runs apply")
	}
}
