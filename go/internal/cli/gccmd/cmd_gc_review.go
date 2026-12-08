package gccmd

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/diskfloor"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxfile"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

func runGCReview(args []string, stdout, stderr io.Writer, deps Deps) int {
	return runGCReviewWith(args, deps.getwd, filepath.Abs, stdout, stderr, deps)
}

type gcReviewArgs struct {
	projectRoot string
	wave        int
	asJSON      bool
}

func parseGCReviewArgs(args []string, stderr io.Writer) (gcReviewArgs, bool) {
	var a gcReviewArgs
	fs := flag.NewFlagSet("evolve gc review", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&a.projectRoot, "project-root", "", "repository root `dir` to review")
	fs.IntVar(&a.wave, "wave", 0, "wave number to record (defaults to the last recorded wave)")
	fs.BoolVar(&a.asJSON, "json", false, "print the review record as JSON")
	if err := fs.Parse(args); err != nil {
		return a, false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "evolve gc review: unexpected argument %q\n", fs.Arg(0))
		return a, false
	}
	hasWaveFlag := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "wave" {
			hasWaveFlag = true
		}
	})
	if hasWaveFlag && a.wave <= 0 {
		fmt.Fprintf(stderr, "evolve gc review: --wave must be positive\n")
		return a, false
	}
	return a, true
}

func runGCReviewWith(args []string, getwdFn func() (string, error), abs func(string) (string, error), stdout, stderr io.Writer, deps Deps) int {
	parsed, ok := parseGCReviewArgs(args, stderr)
	if !ok {
		return exitUsage
	}
	root := parsed.projectRoot
	if root == "" {
		cwd, err := getwdFn()
		if err != nil {
			fmt.Fprintf(stderr, "evolve gc review: WARN: cwd unreadable: %v\n", err)
			return exitOK
		}
		root = cwd
	}
	r := newGCRun(context.Background(), false, io.Discard, stderr, deps)
	r.abs = abs
	resolved, pol, _, polOK := r.loadFullPolicy(root)
	if !polOK {
		resolved = root
		pol = policy.Policy{}
	}
	gcPol := Block(pol)
	evolveDir := filepath.Join(resolved, ".evolve")
	goCacheSrc, goCacheErr := r.reviewGoCacheSource()
	cc := gc.CheckContext{
		ProjectRoot: resolved,
		EvolveDir:   evolveDir,
		Policy:      gcPol,
		Worktrees:   deps.worktreeGCOptions(resolved, evolveDir, gcPol.Worktrees, io.Discard),
		Processes:   r.processSource(resolved, gcPol.TempTTLHours),
		GoCache:     goCacheSrc,
		TempRoot:    r.tempRoot,
	}
	start := time.Now()
	rec := gc.RunReview(context.Background(), gc.ReviewOptions{
		Wave:         resolveReviewWave(parsed.wave, evolveDir, stderr),
		Context:      cc,
		DiskReadings: r.reviewDiskReadings(resolved, pol),
		GoCacheError: goCacheErr,
	})
	recordPath := filepath.Join(evolveDir, "gc-reviews", fmt.Sprintf("wave-%d.json", rec.Wave))
	if err := atomicwrite.JSON(recordPath, rec); err != nil {
		fmt.Fprintf(stderr, "evolve gc review: WARN: write record %s: %v\n", recordPath, err)
	}
	emitGCReviewSignal(evolveDir, rec, time.Since(start), stderr)
	fileReviewInboxItems(evolveDir, rec, stderr)
	printGCReviewReport(rec, parsed.asJSON, stdout, stderr, deps)
	return exitOK
}

func resolveReviewWave(explicit int, evolveDir string, stderr io.Writer) int {
	if explicit > 0 {
		return explicit
	}
	records, err := wave.NewStore(evolveDir).Records()
	if err != nil {
		fmt.Fprintf(stderr, "evolve gc review: WARN: read wave history: %v\n", err)
		return 0
	}
	if len(records) == 0 {
		return 0
	}
	return records[len(records)-1].Number
}

func (r gcRun) reviewGoCacheSource() (gc.GoCacheSource, error) {
	dir, err := gcGoCacheDir(r.ctx)
	if errors.Is(err, exec.ErrNotFound) {
		return gc.GoCacheSource{}, nil
	}
	if err != nil {
		return gc.GoCacheSource{}, err
	}
	return gc.GoCacheSource{Dir: dir}, nil
}

func (r gcRun) reviewDiskReadings(projectRoot string, pol policy.Policy) []gc.ReviewDiskReading {
	res, err := pol.GCDiskFloor(r.stderr)
	if err != nil {
		return []gc.ReviewDiskReading{{
			Name:       "evolve",
			Threshold:  gcSize(int64(diskfloor.DefaultGCWarnBytes)),
			Unreadable: fmt.Sprintf("unreadable (%v)", err),
		}}
	}
	floor, warn := res.FloorBytes, res.WarnBytes
	thresh := gcSize(int64(warn))
	targets := []struct {
		name string
		path string
	}{
		{"temp", r.tempRoot},
		{"evolve", projectRoot},
	}
	seen := map[string]bool{}
	var out []gc.ReviewDiskReading
	for _, tgt := range targets {
		if seen[tgt.path] {
			continue
		}
		seen[tgt.path] = true
		d := classifyDiskFree(tgt.path, floor, warn)
		if d.level == diskUnreadable {
			out = append(out, gc.ReviewDiskReading{
				Name:       tgt.name,
				Threshold:  thresh,
				Unreadable: fmt.Sprintf("unreadable (%v)", d.err),
			})
			continue
		}
		out = append(out, gc.ReviewDiskReading{
			Name:      tgt.name,
			Reading:   gcSize(int64(d.free)),
			Threshold: thresh,
			UnderWarn: d.level == diskUnderWarn || d.level == diskUnderFloor,
		})
	}
	return out
}

func emitGCReviewSignal(evolveDir string, rec gc.ReviewRecord, elapsed time.Duration, stderr io.Writer) {
	code := signalcenter.CodeGCReviewPass
	sev := signalcenter.SeverityInfo
	failed := 0
	for _, r := range rec.Rows {
		if r.Verdict == gc.ReviewVerdictFAIL {
			failed++
		}
	}
	if rec.Verdict == gc.ReviewVerdictFAIL {
		code = signalcenter.CodeGCReviewFail
		sev = signalcenter.SeverityWarn
	}
	ev := signalcenter.Event{
		Module:   signalcenter.ModuleGC,
		Origin:   "gccmd.runGCReview",
		Kind:     signalcenter.KindHostSentinel,
		Severity: sev,
		Code:     code,
		Reason:   fmt.Sprintf("wave %d gc review verdict %s (%d row(s), %d failed)", rec.Wave, rec.Verdict, len(rec.Rows), failed),
		Fields: map[string]string{
			"wave":        strconv.Itoa(rec.Wave),
			"verdict":     rec.Verdict,
			"rows":        strconv.Itoa(len(rec.Rows)),
			"failed":      strconv.Itoa(failed),
			"duration_ms": strconv.FormatInt(elapsed.Milliseconds(), 10),
		},
	}
	stream := filepath.Join(evolveDir, signalcenter.StreamFileName)
	if err := signalcenter.AppendEvent(stream, ev); err != nil {
		fmt.Fprintf(stderr, "evolve gc review: WARN: emit signal: %v\n", err)
	}
}

func fileReviewInboxItems(evolveDir string, rec gc.ReviewRecord, stderr io.Writer) {
	inboxDir := filepath.Join(evolveDir, "inbox")
	filed := map[string]bool{}
	for _, r := range rec.Rows {
		if r.Verdict != gc.ReviewVerdictFAIL || r.Action != gc.ReviewActionFileItem || filed[r.Check] {
			continue
		}
		filed[r.Check] = true
		id := fmt.Sprintf("gc-review-%s-wave-%d", r.Check, rec.Wave)
		raw, _ := json.Marshal(map[string]any{
			"id":             id,
			"title":          fmt.Sprintf("gc review %s/%s failed in wave %d", r.Check, r.Row, rec.Wave),
			"kind":           inboxbatch.KindRefState,
			"origin":         inboxbatch.OriginCycle,
			"priority_class": inboxbatch.ClassStability,
			"weight":         0.6,
			"summary":        fmt.Sprintf("evolve gc review wave %d: %s/%s read %s against threshold %s.", rec.Wave, r.Check, r.Row, r.Reading, r.Threshold),
			"fix":            fmt.Sprintf("Inspect and resolve the %s/%s discrepancy recorded in .evolve/gc-reviews/wave-%d.json.", r.Check, r.Row, rec.Wave),
			"acceptance":     []string{fmt.Sprintf("evolve gc review reports PASS on %s/%s", r.Check, r.Row)},
			"files":          []string{"go/internal/gc/review.go"},
		})
		if _, err := inboxfile.Mint(inboxDir, raw, time.Now); err != nil {
			fmt.Fprintf(stderr, "evolve gc review: WARN: file inbox item %s: %v\n", id, err)
		}
	}
}

func printGCReviewReport(rec gc.ReviewRecord, asJSON bool, stdout, stderr io.Writer, deps Deps) {
	if asJSON {
		_ = deps.printVerbJSON("gc review", rec, stdout, stderr)
		return
	}
	fmt.Fprintf(stdout, "evolve gc review wave %d: %s\n", rec.Wave, rec.Verdict)
	for _, r := range rec.Rows {
		fmt.Fprintf(stdout, "  %s/%s: reading=%s threshold=%s verdict=%s action=%s\n", r.Check, r.Row, r.Reading, r.Threshold, r.Verdict, r.Action)
	}
}
