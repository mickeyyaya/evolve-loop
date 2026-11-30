package bridge

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/sandbox"
	"github.com/mickeyyaya/evolve-loop/go/internal/committedset"
	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/inputindex"
	"github.com/mickeyyaya/evolve-loop/go/internal/isolation"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

var loginSecrets = []string{".codex/auth.json", ".gemini/oauth_creds.json", ".gemini/google_accounts.json"}

const (
	logShowPath    = "/usr/bin/log"
	readReportCap  = 20
	logShowTimeout = 10 * time.Second

	sandboxExecPath     = "/usr/bin/sandbox-exec"
	ruleCellFence       = "cell.fence"
	reportFenceDeadline = 60 * time.Second
	reportPollInterval  = time.Second
)

func (deps Deps) readStage() string {
	return deps.isolationStage(deps.ReadStage, policy.Policy.IsolationReadStage)
}

func (deps Deps) readIsolation(req SandboxWrapRequest, home string) sandbox.ReadIsolation {
	stage := deps.readStage()
	if stage == envStageOff || req.Workspace == "" || req.RepoRoot == "" {
		return sandbox.ReadIsolation{}
	}
	ri := sandbox.ReadIsolation{
		Enforce: stage == envStageEnforce, Tag: req.Tag, RawSuffixes: inputindex.RawOutputSuffixes(),
		Workspace: canonicalOrSelf(req.Workspace),
	}
	if runs := canonicalOrSelf(filepath.Join(req.RepoRoot, ".evolve", "runs")); isDir(runs) {
		ri.RunsDir = runs
	}
	if bridgeDir := filepath.Join(ri.Workspace, ".bridge"); isDir(bridgeDir) {
		ri.RawDirs = []string{bridgeDir}
	}
	ri.Grants, ri.ReportOnly = deps.indexGrants(req, ri.RunsDir)
	ri.RawFiles = rawFilesOf(ri.Workspace)
	ri.SecretDirs, ri.SecretFiles = secretsOf(home, homeReadsOf(req.CLI))
	ri.PinnedFiles = []string{filepath.Join(ri.Workspace, committedset.LanePinFile)}
	return ri
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func canonicalOrSelf(path string) string {
	if real, err := canonicalSandboxPath(path); err == nil {
		return real
	}
	return path
}

func (deps Deps) indexGrants(req SandboxWrapRequest, runsDir string) (grants, reportOnly []string) {
	paths, err := inputindex.ReadablePaths(req.RepoRoot, req.Workspace)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) && deps.Stderr != nil {
			fmt.Fprintf(deps.Stderr, "[bridge] WARN input index of %s: %v (the cell gets no index grants)\n", req.Phase, err)
		}
		return nil, nil
	}
	root := canonicalOrSelf(req.RepoRoot)
	grants = make([]string, 0, len(paths))
	for _, p := range paths {
		real := canonicalOrSelf(p)
		switch {
		case inputindex.IsRawOutput(real):
		case runsDir != "" && within(runsDir, real):
			grants = append(grants, real)
		case runsDir != "" && within(root, real):
			reportOnly = append(reportOnly, real)
		}
	}
	return grants, reportOnly
}

func rawFilesOf(workspace string) []string {
	entries, _ := os.ReadDir(workspace)
	var out []string
	for _, e := range entries {
		if !e.IsDir() && inputindex.IsRawOutput(e.Name()) {
			out = append(out, filepath.Join(workspace, e.Name()))
		}
	}
	return out
}

func homeReadsOf(cli string) []string {
	m, err := loadManifestRaw(cli)
	if err != nil {
		return nil
	}
	return m.HomeReads
}

func ownsLogin(reads []string, rel string) bool {
	return slices.ContainsFunc(reads, func(entry string) bool {
		below, ok := homeReadRel(entry)
		return ok && pathCovers(below, rel)
	})
}

func secretsOf(home string, reads []string) (dirs, files []string) {
	if home == "" {
		return nil, nil
	}
	for _, rel := range sandbox.HomeSecrets {
		if ownsLogin(reads, rel) {
			continue
		}
		path := canonicalOrSelf(filepath.Join(home, rel))
		info, err := os.Stat(path)
		switch {
		case err != nil:
		case info.IsDir():
			dirs = append(dirs, path)
		default:
			files = append(files, path)
		}
	}
	return dirs, files
}

type readReport struct {
	denied                  bool
	target, rule, invariant string
	process, pid            string
}

var cellTag = regexp.MustCompile(`^[A-Za-z0-9._:/-]+$`)

var readReportLine = regexp.MustCompile(`^Sandbox: (?:([^\n]*?)\((\d+)\) )?(allow|deny)(?:\(\d+\))? \S+ ([^\n]+)\n` + regexp.QuoteMeta(sandbox.CellMessagePrefix) + `\S+ rule=(\S+) inv=(I\d+)`)

func parseReadReports(raw []byte) []readReport {
	var out []readReport
	seen := map[string]bool{}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() && len(out) < readReportCap {
		var event struct {
			EventMessage string `json:"eventMessage"`
		}
		if json.Unmarshal(scanner.Bytes(), &event) != nil {
			continue
		}
		m := readReportLine.FindStringSubmatch(event.EventMessage)
		if m == nil {
			continue
		}
		key := m[5] + "\x00" + m[4] + "\x00" + m[1]
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, readReport{denied: m[3] == "deny", target: m[4], rule: m[5], invariant: m[6], process: m[1], pid: m[2]})
	}
	return out
}

type readCause string

const (
	causeFenceDeadline readCause = "fence-deadline"
	causeCancelled     readCause = "cancelled"
	causeFenceWrite    readCause = "fence-write"
	causeReportRead    readCause = "report-read"
)

var causeSeverity = map[readCause]signalcenter.Severity{
	causeFenceDeadline: signalcenter.SeverityWarn,
	causeCancelled:     signalcenter.SeverityInfo,
	causeFenceWrite:    signalcenter.SeverityWarn,
	causeReportRead:    signalcenter.SeverityWarn,
}

type readGap struct {
	cause   readCause
	elapsed time.Duration
}

func (deps Deps) reportReadViolations(ctx context.Context, cfg *Config, since time.Time) {
	stage := deps.readStage()
	if !deps.readReportsApply(cfg) || stage == envStageOff {
		deps.recordContextAccess(cfg, nil, inputindex.AccessSourceNone)
		return
	}
	raw, gap, err := deps.cellReports(ctx, cfg.DispatchID, since)
	if err != nil {
		deps.warnReports("%v", err)
		deps.emitReadUnmeasured(cfg, stage, readGap{cause: causeReportRead})
		deps.recordContextAccess(cfg, nil, inputindex.AccessSourceNone)
		return
	}
	for _, g := range groupReadReports(parseReadReports(raw)) {
		deps.emitReadViolation(cfg, stage, g)
	}
	source := inputindex.AccessSourceSandbox
	if gap.cause != "" {
		source = inputindex.AccessSourceNone
		deps.emitReadUnmeasured(cfg, stage, gap)
	}
	deps.recordContextAccess(cfg, parseGrantReports(raw), source)
}

func (deps Deps) emitReadUnmeasured(cfg *Config, stage string, gap readGap) {
	fields := map[string]string{"stage": stage, "cause": string(gap.cause)}
	if gap.cause == causeFenceDeadline || gap.cause == causeCancelled {
		fields["elapsed"] = gap.elapsed.Round(time.Second).String()
	}
	deps.emitContext(cfg, contextSignal{origin: reportReadOrigin, severity: causeSeverity[gap.cause], code: isolation.CodeReadUnmeasured},
		"the cell "+cfg.Agent+" has an incomplete read report ("+string(gap.cause)+"); its reads count as unmeasured", fields)
}

func (deps Deps) warnReports(format string, args ...any) {
	if deps.Stderr != nil {
		fmt.Fprintf(deps.Stderr, "[bridge] WARN isolation read reports: "+format+"\n", args...)
	}
}

func (deps Deps) cellReports(parent context.Context, tag string, since time.Time) ([]byte, readGap, error) {
	ctx := context.WithoutCancel(parent)
	if deps.SandboxFence == nil {
		raw, err := deps.SandboxReports(ctx, tag, since)
		return raw, readGap{}, err
	}
	if err := deps.SandboxFence(ctx, tag); err != nil {
		deps.warnReports("write the fence: %v", err)
		raw, err := deps.SandboxReports(ctx, tag, since)
		return raw, readGap{cause: causeFenceWrite}, err
	}
	start, deadline := deps.Now(), cmp.Or(deps.ReportFenceDeadline, reportFenceDeadline)
	var slept time.Duration
	for {
		raw, err := deps.SandboxReports(ctx, tag, since)
		if err != nil || fenced(raw, tag) {
			return raw, readGap{}, err
		}
		cancelled := parent.Err() != nil
		if elapsed := max(deps.Now().Sub(start), slept); elapsed >= deadline || cancelled {
			deps.warnReports("no fence of the cell after %s; its reads count as unmeasured", elapsed.Round(time.Second))
			cause := causeFenceDeadline
			if cancelled {
				cause = causeCancelled
			}
			return raw, readGap{cause: cause, elapsed: elapsed}, nil
		}
		deps.Sleep(reportPollInterval)
		slept += reportPollInterval
	}
}

func fenced(raw []byte, tag string) bool {
	want := fenceMessage(tag)
	for _, line := range bytes.Split(raw, []byte("\n")) {
		var event struct {
			EventMessage string `json:"eventMessage"`
		}
		if json.Unmarshal(line, &event) == nil && strings.Contains(event.EventMessage, want) {
			return true
		}
	}
	return false
}

func fenceMessage(tag string) string {
	return sandbox.CellMessagePrefix + tag + " rule=" + ruleCellFence
}

func sandboxFence(binary string) func(context.Context, string) error {
	return func(ctx context.Context, tag string) error {
		ctx, cancel := context.WithTimeout(ctx, logShowTimeout)
		defer cancel()
		profile := fmt.Sprintf(`(version 1)(allow default)(allow file-read-data (literal "/dev/null") (with report) (with message %q))`, fenceMessage(tag))
		return sysexec.Command(ctx, binary, "-p", profile, "/bin/cat", "/dev/null").Run()
	}
}

func (deps Deps) readReportsApply(cfg *Config) bool {
	sandboxed := cfg.Worktree != "" || cfg.RequireSandbox
	return deps.SandboxReports != nil && cmp.Or(deps.hostOS, runtime.GOOS) == "darwin" && cellTag.MatchString(cfg.DispatchID) && cfg.Workspace != "" &&
		sandboxed && strings.TrimSpace(deps.SandboxMode) != config.SandboxModeOff
}

func relToProject(root, target string) string {
	if root == "" {
		return target
	}
	canonical := canonicalOrSelf(root)
	if !filepath.IsAbs(target) || !within(canonical, target) {
		return target
	}
	rel, _ := filepath.Rel(canonical, target)
	return filepath.ToSlash(rel)
}

type readGroup struct {
	readReport
	count, refused int
}

func groupReadReports(reports []readReport) []readGroup {
	var out []readGroup
	index := map[string]int{}
	for _, r := range reports {
		i, ok := index[r.invariant]
		if !ok {
			index[r.invariant] = len(out)
			out = append(out, readGroup{readReport: r})
			i = len(out) - 1
		}
		out[i].count++
		if r.denied {
			if out[i].refused == 0 {
				out[i].readReport = r
			}
			out[i].refused++
		}
	}
	return out
}

func (deps Deps) emitReadViolation(cfg *Config, stage string, r readGroup) {
	id := configIdentity(cfg)
	action := "logged"
	if r.refused > 0 {
		action = "refused"
	}
	target := relToProject(cfg.ProjectRoot, r.target)
	n, _ := strconv.Atoi(strings.TrimPrefix(r.invariant, "I"))
	deps.Signals.Emit(signalcenter.Event{
		Cycle: id.cycle, RunID: id.runID, Phase: id.phase, Module: signalcenter.ModuleIsolation, Origin: reportReadOrigin,
		Kind: signalcenter.KindIsolationViolation, Severity: signalcenter.SeverityWarn, Code: isolation.ViolationCode(n),
		Reason: "the cell " + cfg.Agent + " read " + target + " outside its grants",
		Fields: map[string]string{
			"invariant": r.invariant, "stage": stage, "action": action, "cell": cfg.Agent, "family": cfg.CLI,
			"target": target, "rule": r.rule, "source": "sbpl-report", "process": r.process, "pid": r.pid,
			"count": strconv.Itoa(r.count), "refused_count": strconv.Itoa(r.refused),
		},
	})
}

func logShowReports(binary string) func(context.Context, string, time.Time) ([]byte, error) {
	return func(ctx context.Context, tag string, since time.Time) ([]byte, error) {
		ctx, cancel := context.WithTimeout(ctx, logShowTimeout)
		defer cancel()
		predicate := fmt.Sprintf(`sender == "Sandbox" AND eventMessage CONTAINS "%s%s "`, sandbox.CellMessagePrefix, tag)
		return sysexec.Command(ctx, binary, "show", "--style", "ndjson", "--start", since.Local().Format(time.DateTime), "--predicate", predicate).Output()
	}
}

const reportReadOrigin = "bridge.reportReadViolations"
