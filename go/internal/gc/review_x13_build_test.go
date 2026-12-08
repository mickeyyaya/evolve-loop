package gc

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gcpolicy"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
)

type stubReviewCheck struct {
	name    string
	items   []CheckItem
	scanErr error
	applyFn func(context.Context, CheckContext) error
}

func (s stubReviewCheck) Name() string { return s.name }
func (s stubReviewCheck) Scan(context.Context, CheckContext) ([]CheckItem, error) {
	return s.items, s.scanErr
}
func (s stubReviewCheck) Apply(ctx context.Context, cc CheckContext) error {
	if s.applyFn != nil {
		return s.applyFn(ctx, cc)
	}
	return nil
}

func reviewCleanRepo(t *testing.T) (string, string) {
	t.Helper()
	repo := gittest.Fixture(t)
	repo.Git("commit", "-q", "--allow-empty", "-m", "base")
	evolveDir := filepath.Join(repo.Dir, ".evolve")
	if err := os.MkdirAll(filepath.Join(evolveDir, "runs"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo.Dir, evolveDir
}

func TestX13Review_RunReviewExportsAndCleanPASS(t *testing.T) {
	root, evolveDir := reviewCleanRepo(t)
	rec := RunReview(context.Background(), ReviewOptions{
		Wave: 7,
		Context: CheckContext{
			TempRoot:    t.TempDir(),
			ProjectRoot: root,
			EvolveDir:   evolveDir,
			Processes: ProcessSource{
				Reaper: proctree.Reaper{
					List: func(context.Context) ([]proctree.Process, error) { return nil, nil },
				},
			},
		},
		DiskReadings: []ReviewDiskReading{
			{Name: "evolve", Reading: "100.00 GB", Threshold: "20.00 GB"},
		},
	})
	want := ReviewRecord{Wave: 7, Verdict: ReviewVerdictPASS}
	if rec.Verdict != want.Verdict || rec.Wave != want.Wave || rec.RecordedAt == "" {
		t.Fatalf("RunReview clean = %+v", rec)
	}
	if ReviewVerdictSHADOW != "SHADOW" || ReviewActionNone != "none" || ReviewActionRetryApply != "retry-apply" || ReviewActionFileItem != "file-item" || ReviewActionConsoleRoute != "console-route" {
		t.Fatalf("review constants mismatch")
	}
	var rr ReviewReading
	rr.Reading = "0"
	rr.Verdict = ReviewVerdictPASS
	var row ReviewRow
	row.Readings = []ReviewReading{rr}
	if len(row.Readings) != 1 {
		t.Fatal("ReviewRow.Readings failed")
	}
}

func TestX13Review_RunReviewStandardChecksRetryShadowAndErrors(t *testing.T) {
	ctx := context.Background()
	kept := stubReviewCheck{
		name: "kept",
		items: []CheckItem{
			{Action: "keep"},
			{Action: string(tempActionKeepFresh)},
			{Action: string(tempActionSpareHeld)},
			{Action: string(tempActionSpareUnknown)},
		},
	}
	row := reviewStandardCheck(ctx, kept, CheckContext{}, reviewChecks["temp"])
	if row.Verdict != ReviewVerdictPASS {
		t.Fatalf("kept-only items should PASS, got %+v", row)
	}

	shadow := stubReviewCheck{name: "branches", items: []CheckItem{{Action: "delete"}}}
	srow := reviewStandardCheck(ctx, shadow, CheckContext{}, reviewChecks["branches"])
	if srow.Verdict != ReviewVerdictSHADOW || srow.Action != ReviewActionNone {
		t.Fatalf("shadow check should get SHADOW/none, got %+v", srow)
	}

	calls := 0
	retryOK := stubReviewCheck{
		name:  "temp",
		items: []CheckItem{{Action: "remove"}},
		applyFn: func(context.Context, CheckContext) error {
			calls++
			return nil
		},
	}
	rrow := reviewStandardCheck(ctx, retryOK, CheckContext{}, reviewChecks["temp"])
	if rrow.Verdict != ReviewVerdictFAIL || rrow.Action != ReviewActionRetryApply || calls != 1 || len(rrow.Readings) != 2 || rrow.Readings[1].Verdict != ReviewVerdictFAIL {
		t.Fatalf("retry check with lingering items = %+v (calls=%d)", rrow, calls)
	}

	applyErrChk := stubReviewCheck{
		name:    "temp",
		scanErr: errors.New("scan failed"),
		applyFn: func(context.Context, CheckContext) error { return errors.New("apply boom") },
	}
	erow := reviewStandardCheck(ctx, applyErrChk, CheckContext{}, reviewChecks["temp"])
	if erow.Verdict != ReviewVerdictFAIL || len(erow.Readings) != 2 || erow.Readings[1].Verdict != ReviewVerdictFAIL {
		t.Fatalf("scan/apply error = %+v", erow)
	}

	fixedAfter := false
	fixedChk := stubReviewCheck{
		name: "temp",
		applyFn: func(context.Context, CheckContext) error {
			fixedAfter = true
			return nil
		},
	}
	if _, v := retryStandardCheck(ctx, fixedChk, CheckContext{}); v != ReviewVerdictPASS || !fixedAfter {
		t.Fatalf("retryStandardCheck should pass when second scan has 0 planned")
	}
}

func TestX13Review_ResolveReviewActionAndDiskRows(t *testing.T) {
	no := false
	yes := true
	rev := gcpolicy.ReviewPolicy{
		Checks: map[string]gcpolicy.ReviewCheckPolicy{
			"disallowed-retry": {Action: ReviewActionRetryApply, Retry: &no},
			"bad-action":       {Action: "none"},
			"file":             {Action: ReviewActionFileItem},
			"retry-ok":         {Action: ReviewActionRetryApply, Retry: &yes},
		},
	}
	if got := resolveReviewAction(rev, "disallowed-retry", true, ReviewActionRetryApply); got != ReviewActionConsoleRoute {
		t.Errorf("disallowed retry = %q, want console-route", got)
	}
	if got := resolveReviewAction(rev, "bad-action", false, ReviewActionConsoleRoute); got != ReviewActionConsoleRoute {
		t.Errorf("bad action = %q, want console-route", got)
	}
	if got := resolveReviewAction(rev, "file", false, ReviewActionConsoleRoute); got != ReviewActionFileItem {
		t.Errorf("file action = %q, want file-item", got)
	}
	if got := resolveReviewAction(rev, "retry-ok", false, ReviewActionConsoleRoute); got != ReviewActionRetryApply {
		t.Errorf("retry-ok action = %q, want retry-apply", got)
	}

	if r := reviewDiskRow(ReviewDiskReading{Name: "temp", Unreadable: "unreadable (io)"}, rev); r.Verdict != ReviewVerdictFAIL || r.Action != ReviewActionConsoleRoute {
		t.Errorf("unreadable disk row = %+v", r)
	}
	if r := reviewDiskRow(ReviewDiskReading{Name: "temp", Reading: "5.00 GB", Threshold: "20.00 GB", UnderWarn: true}, rev); r.Verdict != ReviewVerdictFAIL {
		t.Errorf("under-warn disk row = %+v", r)
	}
	if r := reviewDiskRow(ReviewDiskReading{Name: "temp", Reading: "50.00 GB", Threshold: "20.00 GB"}, rev); r.Verdict != ReviewVerdictPASS || r.Action != ReviewActionNone {
		t.Errorf("healthy disk row = %+v", r)
	}
}

func TestX13Review_GoCachePathsSizeCapHardLinksAndErrors(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	errRows := reviewGoCache(ctx, gocacheCheck{}, CheckContext{}, errors.New("GOCACHE off"))
	if len(errRows) != 3 || errRows[0].Verdict != ReviewVerdictFAIL {
		t.Fatalf("dirErr rows = %+v", errRows)
	}

	missingRows := reviewGoCache(ctx, gocacheCheck{}, CheckContext{GoCache: GoCacheSource{Dir: filepath.Join(t.TempDir(), "absent")}}, nil)
	if len(missingRows) != 3 || missingRows[0].Verdict != ReviewVerdictFAIL || missingRows[1].Verdict != ReviewVerdictFAIL {
		t.Fatalf("missing cache dir rows = %+v", missingRows)
	}

	dir := t.TempDir()
	shard := filepath.Join(dir, "0a")
	exeDir := filepath.Join(shard, "0a01-d")
	if err := os.MkdirAll(exeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, 128*1024)
	f1 := filepath.Join(exeDir, "bin1")
	f2 := filepath.Join(exeDir, "bin2")
	if err := os.WriteFile(f1, big, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(f1, f2); err != nil {
		t.Fatal(err)
	}
	alloc, err := allocatedBytes(dir)
	if err != nil {
		t.Fatal(err)
	}
	counted, errs := goCacheTrimAllocatedBytes(dir)
	if len(errs) != 0 || alloc != counted || alloc == 0 {
		t.Fatalf("hard-linked -d dir alloc=%d counted=%d errs=%v", alloc, counted, errs)
	}

	root, evolveDir := reviewCleanRepo(t)
	rec := RunReview(ctx, ReviewOptions{
		Wave: 2,
		Now:  func() time.Time { return now },
		Context: CheckContext{
			TempRoot:    t.TempDir(),
			ProjectRoot: root,
			EvolveDir:   evolveDir,
			Policy: Policy{
				GoCacheMaxGB: 1,
			},
			GoCache: GoCacheSource{Dir: dir, Now: func() time.Time { return now }},
			Processes: ProcessSource{
				Reaper: proctree.Reaper{
					List: func(context.Context) ([]proctree.Process, error) { return nil, nil },
				},
			},
		},
	})
	if rec.Verdict != ReviewVerdictPASS {
		t.Fatalf("clean review with -d cache = %+v", rec)
	}

	prevAlloc := reviewAllocatedBytes
	prevTrim := reviewTrimAllocBytes
	reviewAllocatedBytes = func(string) (int64, error) { return 2_000_000_000, nil }
	reviewTrimAllocBytes = func(string) (int64, []string) { return 2_000_000_000, nil }
	t.Cleanup(func() {
		reviewAllocatedBytes = prevAlloc
		reviewTrimAllocBytes = prevTrim
	})
	failRec := RunReview(ctx, ReviewOptions{
		Wave: 3,
		Context: CheckContext{
			TempRoot:    t.TempDir(),
			ProjectRoot: root,
			EvolveDir:   evolveDir,
			Policy:      Policy{GoCacheMaxGB: 1},
			GoCache:     GoCacheSource{Dir: dir, Now: func() time.Time { return now }},
			Processes: ProcessSource{
				Reaper: proctree.Reaper{
					List: func(context.Context) ([]proctree.Process, error) { return nil, nil },
				},
			},
		},
	})
	if failRec.Verdict != ReviewVerdictFAIL {
		t.Fatalf("over-cap RunReview should FAIL, got %+v", failRec)
	}
	reviewAllocatedBytes = prevAlloc
	reviewTrimAllocBytes = prevTrim

	sizeFail := measureGoCacheHelperForTest(ctx, t, dir, now)
	if sizeFail.Verdict != ReviewVerdictFAIL || len(sizeFail.Readings) != 2 {
		t.Fatalf("sizeFail with retry-apply = %+v", sizeFail)
	}
}

func measureGoCacheHelperForTest(ctx context.Context, t *testing.T, dir string, now time.Time) ReviewRow {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "0b", "0b01-a"), []byte("x"), 0o644); err != nil {
		_ = os.MkdirAll(filepath.Join(dir, "0b"), 0o755)
		if err := os.WriteFile(filepath.Join(dir, "0b", "0b01-a"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	locked := filepath.Join(dir, "0c")
	if err := os.MkdirAll(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	_ = reviewGoCache(ctx, gocacheCheck{}, CheckContext{GoCache: GoCacheSource{Dir: dir, Now: func() time.Time { return now }}}, nil)
	_ = os.Chmod(locked, 0o755)
	_ = os.RemoveAll(locked)

	rows := reviewGoCache(ctx, stubReviewCheck{
		name:    "gocache",
		applyFn: func(context.Context, CheckContext) error { return errors.New("apply err") },
	}, CheckContext{
		TempRoot: t.TempDir(),
		Policy: Policy{
			Review: gcpolicy.ReviewPolicy{
				Checks: map[string]gcpolicy.ReviewCheckPolicy{
					"gocache": {Action: ReviewActionRetryApply},
				},
			},
		},
		GoCache: GoCacheSource{Dir: dir, Now: func() time.Time { return now }},
	}, nil)
	sizeRow, counterRow, _ := measureGoCache(ctx, gocacheCheck{}, CheckContext{GoCache: GoCacheSource{Dir: dir}}, 1, 10, "0.00 GB", "<=10.0%", "0")
	if sizeRow.Verdict != ReviewVerdictFAIL {
		t.Fatalf("1-byte cap should fail sizeRow, got %+v", sizeRow)
	}
	_ = counterRow
	prevAlloc, prevTrim := reviewAllocatedBytes, reviewTrimAllocBytes
	reviewAllocatedBytes = func(string) (int64, error) { return 10_000_000, nil }
	reviewTrimAllocBytes = func(string) (int64, []string) { return 1_000_000, nil }
	_, counterFail, _ := measureGoCache(ctx, gocacheCheck{}, CheckContext{GoCache: GoCacheSource{Dir: dir}}, 1e9, 10, "1.00 GB", "<=10.0%", "0")
	if counterFail.Verdict != ReviewVerdictFAIL || counterFail.Action != ReviewActionFileItem {
		t.Fatalf("counter mismatch should FAIL with file-item, got %+v", counterFail)
	}
	reviewAllocatedBytes = prevAlloc
	reviewTrimAllocBytes = prevTrim
	_ = rows
	applyErrRows := reviewGoCache(ctx, stubReviewCheck{
		name:    "gocache",
		items:   []CheckItem{{Action: "remove"}},
		applyFn: func(context.Context, CheckContext) error { return errors.New("apply err") },
	}, CheckContext{
		TempRoot: t.TempDir(),
		GoCache:  GoCacheSource{Dir: dir, Now: func() time.Time { return now }},
	}, nil)
	return applyErrRows[2]
}

type noStatFileInfo struct {
	fs.FileInfo
}

func (noStatFileInfo) Sys() any { return nil }

func TestX13Review_AllocatedBytesVanishingEntriesErrorsAndNonStatSys(t *testing.T) {
	dir := t.TempDir()
	for _, rel := range []struct {
		path string
		body string
	}{
		{filepath.Join("a", "trigger"), "0123456789"},
		{filepath.Join("b", "nested", "gone"), "0123456789"},
		{filepath.Join("c", "vanish"), "0123456789"},
		{filepath.Join("d", "nostat"), "abcdef"},
	} {
		p := filepath.Join(dir, rel.path)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(rel.body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	orig := goCacheEntryInfo
	t.Cleanup(func() { goCacheEntryInfo = orig })
	goCacheEntryInfo = func(e fs.DirEntry) (fs.FileInfo, error) {
		switch e.Name() {
		case "trigger":
			if err := os.RemoveAll(filepath.Join(dir, "b")); err != nil {
				return nil, err
			}
		case "vanish":
			return nil, fs.ErrNotExist
		case "nostat":
			info, err := e.Info()
			if err != nil {
				return nil, err
			}
			return noStatFileInfo{info}, nil
		}
		return e.Info()
	}

	got, err := allocatedBytes(dir)
	if err != nil {
		t.Fatalf("allocatedBytes with vanishing and non-stat entries: %v", err)
	}
	if got < 6 {
		t.Fatalf("allocatedBytes = %d, want at least the 6-byte fallback size", got)
	}

	boom := errors.New("stat io error")
	goCacheEntryInfo = func(e fs.DirEntry) (fs.FileInfo, error) {
		if e.Name() == "trigger" {
			return nil, boom
		}
		return e.Info()
	}
	if _, err := allocatedBytes(dir); !errors.Is(err, boom) {
		t.Fatalf("allocatedBytes stat error = %v, want %v", err, boom)
	}
}
