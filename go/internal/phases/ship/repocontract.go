package ship

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/addedtests"
	"github.com/mickeyyaya/evolve-loop/go/internal/changedpkgs"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/gcpolicy"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/repocontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/shiperr"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

var repoContractPackages = repocontract.Packages()

var repoContractSelections = repoContractSelectionsFor(repocontract.UnknownChange())

func repoContractSelectionsFor(changed []string) []repocontract.TestSelection {
	return tierSelections(repocontract.ByNameTestsFor(changed), repocontract.TreeReadingTests())
}

func tierSelections(all, tree []repocontract.TestSelection) []repocontract.TestSelection {
	treeTests := map[string][]string{}
	for _, selection := range tree {
		treeTests[selection.Package] = append(treeTests[selection.Package], selection.Tests...)
	}
	kept := make([]repocontract.TestSelection, 0, len(all))
	for _, selection := range all {
		if !ciparity.EnvExclusivePkg(selection.Package) {
			kept = append(kept, selection)
			continue
		}
		tests := slices.DeleteFunc(slices.Clone(selection.Tests), func(test string) bool { return !slices.Contains(treeTests[selection.Package], test) })
		if len(tests) > 0 {
			kept = append(kept, repocontract.TestSelection{Package: selection.Package, Tests: tests})
		}
	}
	return kept
}

const packWaitDelay = 2 * time.Second

const scanLogName = gcpolicy.ShipRepoContractScanLog

type packOutcome struct {
	failures   []packFailure
	failureLog string
	err        error
	pkgs       []pkgResult

	droppedLines int
}

type packFailure struct{ Package, Test string }

func (f packFailure) String() string {
	if f.Test == "" {
		return f.Package
	}
	return f.Package + "." + f.Test
}

func (o packOutcome) green() bool   { return o.err == nil }
func (o packOutcome) realRed() bool { return o.err != nil && len(o.failures) > 0 }

func (o packOutcome) failedNames() []string {
	names := make([]string, 0, len(o.failures))
	for _, f := range o.failures {
		names = append(names, f.String())
	}
	return names
}

func (o packOutcome) allNamedTests() bool {
	if len(o.failures) == 0 {
		return false
	}
	for _, f := range o.failures {
		if f.Test == "" {
			return false
		}
	}
	return true
}

var repoContractTestFn = defaultRepoContractTest

func defaultRepoContractTest(ctx context.Context, moduleDir string, out packLog, changed []string) packOutcome {
	whole := runRepoContractPackages(ctx, moduleDir, out, repoContractPackages)
	return whole.merged(goTestJSONFn(ctx, moduleDir, out, repoContractSelectionArgs(repoContractSelectionsFor(changed))))
}

func (o packOutcome) merged(next packOutcome) packOutcome {
	return packOutcome{
		failures:   append(append([]packFailure{}, o.failures...), next.failures...),
		failureLog: o.failureLog + next.failureLog,
		err:        errors.Join(o.err, next.err),
		pkgs:       append(append([]pkgResult{}, o.pkgs...), next.pkgs...),

		droppedLines: o.droppedLines + next.droppedLines,
	}
}

func repoContractSelectionArgs(selections []repocontract.TestSelection) []string {
	var packages, tests []string
	for _, selection := range selections {
		packages = append(packages, selection.Package)
		tests = append(tests, selection.Tests...)
	}
	slices.Sort(tests)
	args := append(repoContractTestArgs(nil, nil), "-run", "^("+strings.Join(slices.Compact(tests), "|")+")$")
	return append(args, packages...)
}

func RunRepoContractPack(ctx context.Context, projectRoot, root string, changed []string) (reds []string, diagnostic string, err error) {
	test := func(ctx context.Context, moduleDir string, out packLog) packOutcome {
		return repoContractTestFn(ctx, moduleDir, out, changed)
	}
	return runRecordedPack(ctx, floorRecorderFor(projectRoot), root, test, os.Stderr)
}

func runRecordedPack(ctx context.Context, rec *scanShadow, root string, test func(context.Context, string, packLog) packOutcome, notes io.Writer) (reds []string, diagnostic string, err error) {
	rec.begin(ctx, root)
	var out strings.Builder
	o := test(withScanShadow(ctx, rec), repocontract.ModuleDir(root), packLog{notes: &out, raw: &out})
	rec.observe(o)
	rec.note(notes)
	switch {
	case o.realRed():
		return o.failedNames(), o.failureLog, o.err
	case o.green():
		return nil, "", nil
	}
	return nil, out.String(), o.err
}

func repoContractSuiteNames() []string {
	names := make([]string, 0, len(repoContractPackages))
	for _, pattern := range repoContractPackages {
		names = append(names, path.Base(strings.TrimSuffix(pattern, "/...")))
	}
	return names
}

func runRepoContractPackages(ctx context.Context, moduleDir string, out packLog, packages []string) packOutcome {
	return runRepoContractPackagesWithTags(ctx, moduleDir, out, packages, nil)
}

const repoContractTestTimeout = addedtests.PackageTimeout

func repoContractTestArgs(packages, tags []string) []string {
	args := []string{"test", "-json", "-count=1", "-timeout", repoContractTestTimeout}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	return lanebudget.Args(append(args, packages...))
}

func packagesOf(failures []packFailure) []string {
	seen := map[string]bool{}
	var pkgs []string
	for _, f := range failures {
		if !seen[f.Package] {
			seen[f.Package] = true
			pkgs = append(pkgs, f.Package)
		}
	}
	sort.Strings(pkgs)
	return pkgs
}

func runRepoContractPackagesWithTags(ctx context.Context, moduleDir string, out packLog, packages, tags []string) packOutcome {
	return goTestJSONFn(ctx, moduleDir, out, repoContractTestArgs(packages, tags))
}

var goTestJSONFn = runGoTestJSON

var stdoutPipe = (*exec.Cmd).StdoutPipe

func runRepoContractPackagesAlone(ctx context.Context, moduleDir string, out packLog, failures []packFailure) packOutcome {
	var merged packOutcome
	var errs []string
	for _, pkg := range packagesOf(failures) {
		args := repoContractTestArgs([]string{pkg}, nil)
		fmt.Fprintf(out, "[ship] repo-contract alone re-run: go %s\n", strings.Join(args, " "))
		o := goTestJSONFn(ctx, moduleDir, out, args)
		switch {
		case o.green():
			fmt.Fprintf(out, "[ship] repo-contract alone re-run: %s green by itself\n", pkg)
		case o.realRed():
			fmt.Fprintf(out, "[ship] repo-contract alone re-run: %s still red by itself: %s\n", pkg, strings.Join(o.failedNames(), ", "))
			merged.failures = append(merged.failures, o.failures...)
		default:
			fmt.Fprintf(out, "[ship] repo-contract alone re-run: %s named nothing (%v); its first-run reds stand\n", pkg, o.err)
			merged.failures = append(merged.failures, failuresOf(pkg, failures)...)
		}
		if o.err != nil {
			errs = append(errs, pkg+": "+o.err.Error())
		}
	}
	if len(errs) != 0 {
		merged.err = errors.New(strings.Join(errs, "; "))
	}
	return merged
}

func failuresOf(pkg string, failures []packFailure) []packFailure {
	var out []packFailure
	for _, f := range failures {
		if f.Package == pkg {
			out = append(out, f)
		}
	}
	return out
}

func runGoTestJSON(ctx context.Context, moduleDir string, log packLog, args []string) packOutcome {
	run, skipped := scanShadowFrom(ctx).prune(ctx, moduleDir, args)
	if len(skipped) == 0 {
		return runGoTestJSONArgs(ctx, moduleDir, log, args)
	}
	fmt.Fprintf(log, "[ship] verdict store: skipped %d package(s) green on the same key: %s\n", len(skipped), strings.Join(skipped, " "))
	if run == nil {
		return packOutcome{}
	}
	return runGoTestJSONArgs(ctx, moduleDir, log, run)
}

func runGoTestJSONArgs(ctx context.Context, moduleDir string, log packLog, args []string) packOutcome {
	out := &lockedWriter{w: log.raw}
	cmd := sysexec.Command(ctx, "go", args...)
	cmd.Dir = moduleDir
	cmd.Env = lanebudget.Env(ipcenv.GoTestEnv())
	cancelKillsTheProcessGroup(cmd)
	cmd.WaitDelay = packWaitDelay
	stdout, err := stdoutPipe(cmd)
	if err != nil {
		return packOutcome{err: fmt.Errorf("go test stdout pipe: %w", err)}
	}
	cmd.Stderr = out
	if err := cmd.Start(); err != nil {
		return packOutcome{err: fmt.Errorf("go test start: %w", err)}
	}
	var events io.Reader = stdout
	var tap *pkgResultTap
	if scanShadowFrom(ctx) != nil {
		tap = newPkgResultTap(args)
		events = io.TeeReader(stdout, tap)
	}
	failed, failureLog := classifyPackEvents(events, out)
	outcome := packOutcome{failures: failed, failureLog: failureLog, err: cmd.Wait()}
	if tap != nil {
		outcome.pkgs, outcome.droppedLines = tap.results, tap.dropped
	}
	return outcome
}

func classifyPackEvents(r io.Reader, tee io.Writer) ([]packFailure, string) {
	var failed []packFailure
	failureLog := newPackFailureLog()
	buildFailPkgs := map[string]bool{}
	unattributedBuildFail := false
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		var ev packEvent
		if err := json.Unmarshal(line, &ev); err != nil {
			writeTee(tee, string(line)+"\n")
			continue
		}
		writeTee(tee, ev.Output)
		failureLog.note(ev)
		switch {
		case ev.Action == "fail" && ev.Test != "":
			failed = append(failed, packFailure{Package: ev.Package, Test: ev.Test})
		case ev.Action == "build-fail",
			strings.Contains(ev.Output, "[build failed]"),
			strings.Contains(ev.Output, "[setup failed]"):
			if ev.Package == "" {
				unattributedBuildFail = true
				continue
			}
			buildFailPkgs[ev.Package] = true
		}
	}
	if err := sc.Err(); err != nil {
		writeTee(tee, fmt.Sprintf("[ship] repo-contract gate: event stream read error: %v\n", err))
	}
	failed = failureLog.withoutPassedPackages(failed)
	pkgs := make([]string, 0, len(buildFailPkgs))
	for pkg := range buildFailPkgs {
		pkgs = append(pkgs, pkg)
	}
	sort.Strings(pkgs)
	for _, pkg := range pkgs {
		failed = append(failed, packFailure{Package: pkg + " [build failed]"})
	}
	if unattributedBuildFail && len(pkgs) == 0 {
		failed = append(failed, packFailure{Package: "[build failed] (package unattributed)"})
	}
	return failed, failureLog.drain()
}

type packEvent struct {
	Action      string `json:"Action"`
	Package     string `json:"Package"`
	Test        string `json:"Test"`
	Output      string `json:"Output"`
	ImportPath  string `json:"ImportPath"`
	FailedBuild string `json:"FailedBuild"`
}

type packFailureLog struct {
	pending  map[string]*strings.Builder
	failures map[string]*strings.Builder
	named    map[string]bool
	passed   map[string]bool
	text     strings.Builder
}

func newPackFailureLog() *packFailureLog {
	return &packFailureLog{pending: map[string]*strings.Builder{}, failures: map[string]*strings.Builder{}, named: map[string]bool{}, passed: map[string]bool{}}
}

func (l *packFailureLog) note(ev packEvent) {
	key := ev.Package + "\x00" + ev.Test
	switch {
	case ev.Action == "build-output":
		l.hold(ev.ImportPath, ev.Output)
	case ev.Action == "output":
		l.hold(key, ev.Output)
	case ev.Action == "fail" && ev.Test != "":
		l.named[ev.Package] = true
		l.holdFailure(ev.Package, key)
	case ev.Action == "fail":
		l.flush(ev.FailedBuild)
		if l.named[ev.Package] {
			delete(l.pending, key)
		}
		l.flushFailures(ev.Package)
		l.flush(key)
	case ev.Action == "pass" && ev.Test == "":
		l.passed[ev.Package] = true
		delete(l.failures, ev.Package)
		delete(l.pending, key)
	case ev.Action == "pass" || ev.Action == "skip":
		delete(l.pending, key)
	}
}

func (l *packFailureLog) holdFailure(pkg, key string) {
	b := l.failures[pkg]
	if b == nil {
		b = &strings.Builder{}
		l.failures[pkg] = b
	}
	if p := l.pending[key]; p != nil {
		b.WriteString(p.String())
		delete(l.pending, key)
	}
}

func (l *packFailureLog) flushFailures(pkg string) {
	if b := l.failures[pkg]; b != nil {
		l.text.WriteString(b.String())
		delete(l.failures, pkg)
	}
}

func (l *packFailureLog) withoutPassedPackages(failed []packFailure) []packFailure {
	var out []packFailure
	for _, f := range failed {
		if !l.passed[f.Package] {
			out = append(out, f)
		}
	}
	return out
}

func (l *packFailureLog) drain() string {
	pkgs := make([]string, 0, len(l.failures))
	for pkg := range l.failures {
		pkgs = append(pkgs, pkg)
	}
	sort.Strings(pkgs)
	for _, pkg := range pkgs {
		l.flushFailures(pkg)
	}
	return l.text.String()
}

func (l *packFailureLog) hold(key, output string) {
	b := l.pending[key]
	if b == nil {
		b = &strings.Builder{}
		l.pending[key] = b
	}
	b.WriteString(output)
}

func (l *packFailureLog) flush(key string) {
	if b := l.pending[key]; b != nil {
		l.text.WriteString(b.String())
		delete(l.pending, key)
	}
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func writeTee(tee io.Writer, s string) {
	if tee == nil || s == "" {
		return
	}
	_, _ = io.WriteString(tee, s)
}

func runRepoContractGate(ctx context.Context, gate, root, workspace string, stderr io.Writer) error {
	return runRepoContractGateAt(ctx, gate, root, "HEAD", workspace, stderr, nil)
}

func runRepoContractGateAt(ctx context.Context, gate, root, baseRef, workspace string, stderr io.Writer, cleared func([]string)) error {
	if !repocontract.GateOn(gate) {
		return nil
	}
	scan := openScanLog(workspace, stderr)
	if scan == nil {
		return runRepoContractSteps(ctx, packLog{notes: stderr, raw: stderr}, gate, root, baseRef, workspace, cleared)
	}
	defer func() { _ = scan.Close() }()
	tally := &gateTally{}
	err := runRepoContractSteps(ctx, packLog{notes: scan, raw: scan, tally: tally}, gate, root, baseRef, workspace, func(names []string) {
		tally.flaky = append(tally.flaky, names...)
		if cleared != nil {
			cleared(names)
		}
	})
	fmt.Fprintln(stderr, repoContractSummary(err, *tally, scan.Name()))
	return err
}

func runRepoContractSteps(ctx context.Context, out packLog, gate, root, baseRef, workspace string, cleared func([]string)) error {
	moduleDir := repocontract.ModuleDir(root)
	shadow := scanShadowFrom(ctx)
	shadow.begin(ctx, root)
	defer shadow.finish()
	files, err := changedFilesTwice(out, root, baseRef)
	if err != nil {
		return err
	}
	if err := runFixedPack(ctx, out, gate, root, baseRef, workspace, changedPaths(files)); err != nil {
		return err
	}
	untagged, err := runAddedTestBackstop(ctx, out, root, moduleDir, workspace, files)
	if err != nil {
		return err
	}
	alreadyRun := append(slices.Clone(untagged), receiptPackages(ctx, root)...)
	return runImporterBackstop(ctx, out, root, moduleDir, workspace, files, alreadyRun, cleared)
}

func runFixedPack(ctx context.Context, out packLog, gate, root, baseRef, workspace string, changed []string) error {
	runs, note := repocontract.PackRuns(gate, root)
	moduleDir := repocontract.ModuleDir(root)
	if !runs {
		fmt.Fprintf(out, "[ship] repo-contract scanner pack skipped (module %s, changes vs %s): %s\n", moduleDir, baseRef, note)
		return nil
	}
	if note != "" {
		fmt.Fprintf(out, "[ship] repo-contract gate: %s\n", note)
	}
	fmt.Fprintf(out, "[ship] repo-contract scanner pack: go test -json -count=1 -timeout %s %s (module %s, changes vs %s)\n",
		repoContractTestTimeout,
		strings.Join(repoContractPackages, " "), moduleDir, baseRef)
	fmt.Fprintf(out, "[ship] repo-contract tree-reading and data-read tests by name: go %s\n", strings.Join(repoContractSelectionArgs(repoContractSelectionsFor(changed)), " "))
	return runClassifiedPack(ctx, out, workspace, scannerPackName, func() packOutcome {
		return repoContractTestFn(ctx, moduleDir, out, changed)
	})
}

func changedPaths(files []changedpkgs.ChangedFile) []string {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	return paths
}

func runAddedTestBackstop(ctx context.Context, out packLog, root, moduleDir, workspace string, files []changedpkgs.ChangedFile) (untagged []string, err error) {
	groups, excluded, inspectErr := addedtests.Groups(root, files)
	if inspectErr != nil {
		return nil, shiperr.NewShipError(shiperr.CodeRepoContractInfra, shiperr.ShipClassPrecondition, shiperr.StageAtomicShip,
			fmt.Sprintf("repo-contract added-test backstop: could not inspect an added test's build constraints (%v) — INFRA fault, not a contract violation; safe to re-dispatch", inspectErr))
	}
	for _, path := range excluded {
		fmt.Fprintf(out, "[ship] repo-contract gate: EXCLUDED %s (requires_tmux or another build constraint unavailable on this host; backstop required)\n", path)
	}
	for _, group := range groups {
		fmt.Fprintf(out, "[ship] repo-contract added-test backstop: go test -json -count=1 -timeout %s", repoContractTestTimeout)
		if len(group.Tags) > 0 {
			fmt.Fprintf(out, " -tags %s", strings.Join(group.Tags, ","))
		}
		fmt.Fprintf(out, " %s\n", strings.Join(group.Packages, " "))
		if err := runClassifiedPack(ctx, out, workspace, "added-test backstop", func() packOutcome {
			return runRepoContractPackagesWithTags(ctx, moduleDir, out, group.Packages, group.Tags)
		}); err != nil {
			return nil, err
		}
		if len(group.Tags) == 0 {
			for _, pkg := range group.Packages {
				untagged = append(untagged, pkg+"/...")
			}
		}
	}
	return untagged, nil
}

func runClassifiedPack(ctx context.Context, out io.Writer, workspace, name string, run func() packOutcome) error {
	return runClassifiedPackRetrying(ctx, out, workspace, name, true, run, nil)
}

type aloneRerun struct {
	run     func([]packFailure) packOutcome
	cleared func(names []string)
}

func runClassifiedPackRetrying(ctx context.Context, out io.Writer, workspace, name string, retry bool, run func() packOutcome, alone *aloneRerun) error {
	first := run()
	scanShadowFrom(ctx).observe(first)
	switch {
	case first.green():
		return nil
	case first.realRed():
		verdict, cleared := clearedAlone(out, name, first, alone)
		if cleared {
			return nil
		}
		return contractVerdict(ctx, out, name, verdict)
	}
	if !retry {
		return shiperr.NewShipError(shiperr.CodeRepoContractInfra, shiperr.ShipClassPrecondition, shiperr.StageAtomicShip,
			fmt.Sprintf("repo-contract %s exited nonzero with no test-level failure (%v) — not retried: the pack is too large to run twice inside one ship; INFRA fault, not a contract violation; safe to re-dispatch. Scanner output: %s",
				name, first.err, scanLogHint(workspace)))
	}
	fmt.Fprintf(out, "[ship] repo-contract %s exited nonzero with NO test-level failure (%v) — retrying once before classing it infra (cycle-1402/1403/1405 false-RED class)\n", name, first.err)
	second := run()
	scanShadowFrom(ctx).observe(second)
	switch {
	case second.green():
		fmt.Fprintf(out, "[ship] repo-contract gate: retry GREEN — first failure was infra noise, ship proceeds\n")
		if r, ok := out.(infraRetryRecorder); ok {
			r.recordInfraRetry(name)
		}
		return nil
	case second.realRed():
		return contractVerdict(ctx, out, name, second)
	}
	return shiperr.NewShipError(shiperr.CodeRepoContractInfra, shiperr.ShipClassPrecondition, shiperr.StageAtomicShip,
		fmt.Sprintf("repo-contract %s exited nonzero TWICE with no test-level failure (attempt 1: %v; attempt 2: %v) — INFRA fault, not a contract violation; safe to re-dispatch. Scanner output: %s",
			name, first.err, second.err, scanLogHint(workspace)))
}

const aloneRerunMaxFailures = 3

const CodeBackstopFlake signalcenter.Code = "SHIP_BACKSTOP_FLAKE"

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleShip, CodeBackstopFlake, "the importer backstop named red tests that were green when their packages re-ran by themselves, without the pack's concurrent load; the ship proceeded on that evidence — recurrence is a hygiene item, not proof of a timing window")
}

func backstopFlakeSignal(signals *signalcenter.Center, cycle int) func(names []string) {
	return func(names []string) {
		if signals == nil {
			return
		}
		signals.Emit(signalcenter.Event{
			Cycle: cycle, Phase: "ship",
			Module: signalcenter.ModuleShip, Origin: "Phase.runNative", Kind: signalcenter.KindShipWarning,
			Severity: signalcenter.SeverityWarn, Code: CodeBackstopFlake,
			Reason: "importer backstop: green when their packages re-ran by themselves (evidence, not proof): " + strings.Join(names, ", "),
		})
	}
}

func clearedAlone(out io.Writer, name string, first packOutcome, alone *aloneRerun) (packOutcome, bool) {
	if alone == nil || !first.allNamedTests() || len(first.failures) > aloneRerunMaxFailures {
		return first, false
	}
	names := first.failedNames()
	fmt.Fprintf(out, "[ship] repo-contract %s: %d named red(s) — re-running each red package by itself, without the pack's concurrent load, before any is the lane's RED: %s\n", name, len(first.failures), strings.Join(names, ", "))
	second := alone.run(first.failures)
	switch {
	case second.green():
		fmt.Fprintf(out, "[ship] WARN %s repo-contract %s: %s green when their packages ran by themselves — one re-run without the pack's load is flake evidence, not proof; the ship proceeds\n", CodeBackstopFlake, name, strings.Join(names, ", "))
		if alone.cleared != nil {
			alone.cleared(names)
		}
		return second, true
	case second.realRed():
		return second, false
	}
	return first, false
}

func contractRed(packName string, o packOutcome) error {
	detail := packName
	switch packName {
	case scannerPackName:
		detail = "fixed scanner pack (" + strings.Join(repoContractSuiteNames(), ", ") + ")"
	case "importer backstop":
		detail = "importer backstop (the packages that import what this ship changes)"
	}
	return shiperr.NewShipError(shiperr.CodeRepoContractGate, shiperr.ShipClassPrecondition, shiperr.StageAtomicShip,
		fmt.Sprintf("repo-contract %s RED in the lane worktree (%v) — failing: %s — pushing would red main; land the green fix or use an explicit t.Skip for an intentionally red-first reproducer",
			detail, o.err, strings.Join(o.failedNames(), ", ")))
}

func openScanLog(workspace string, stderr io.Writer) *os.File {
	if workspace == "" {
		return nil
	}
	path := filepath.Join(workspace, scanLogName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		fmt.Fprintf(stderr, "[ship] repo-contract gate: scan log %s unavailable (%v) — continuing with stderr-only diagnostics\n", path, err)
		return nil
	}
	fmt.Fprintf(f, "[ship] repo-contract gate: run started %s\n", time.Now().UTC().Format(time.RFC3339))
	return f
}

func scanLogHint(workspace string) string {
	if workspace == "" {
		return "stderr only (no run workspace)"
	}
	return filepath.Join(workspace, scanLogName)
}
