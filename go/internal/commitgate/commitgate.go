// Package commitgate is the pre-commit quality gate that `evolve commit-gate run`
// runs for the /commit skill. See docs/architecture/packages/internal-commitgate.md.
package commitgate

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/launchrecord"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/treestate"
)

const (
	ExitPass        = 0
	ExitFail        = 1
	ExitGitFatal    = 2
	ExitToolMissing = 3
	ExitBadArgs     = 10
)

const AttestDirName = ".commit-gate"

const FilesFormat = "whitespace-separated list of paths"

type Runner = sysexec.RunFunc

type RepoContractStep func(ctx context.Context, root string) (refusals []string, err error)

type CoverScope struct {
	ModuleDir string
	Base      string
	Profile   string
	Packages  []string
	Tags      []string
}

type CoverChangedStep func(ctx context.Context, scope CoverScope) (problems []string, err error)

type Options struct {
	RepoRoot  string
	Reviewers string
	Files     string
	NoInstall bool
	AttestDir string
	ReviewDir string
	Env       []string
	Runner    Runner
	Now       func() time.Time

	RepoContract RepoContractStep
	CoverChanged CoverChangedStep

	LintBudget time.Duration

	TestInstall  string
	ForceMissing string
	lookPath     func(string) (string, error)
	relPath      func(base, target string) (string, error)
}

type Result struct {
	ExitCode      int
	Logs          []string
	Attestation   *Attestation
	ChecksPassed  []string
	Langs         []string
	reviewRuns    []ReviewRun
	launchRecords []launchrecord.Record
}

func (r *Result) log(format string, a ...any) {
	r.Logs = append(r.Logs, "[commit-gate] "+fmt.Sprintf(format, a...))
}

func (o Options) Run(ctx context.Context) *Result {
	res := &Result{ExitCode: ExitPass}
	if o.lookPath == nil {
		o.lookPath = lookPathDefault
	}

	if o.ReviewDir == "" {
		res.log("no review store directory: the gate cannot record the review of this change")
		res.ExitCode = ExitGitFatal
		return res
	}

	files, code := o.changedFiles(ctx, res)
	if code == ExitPass {
		code = o.refuseWhatNeverCommits(ctx, files, res)
	}
	if code != ExitPass {
		res.ExitCode = code
		return res
	}
	langs := detectLangs(files)
	res.Langs = langs
	if o, code = o.resolveReviewRuns(ctx, res); code != ExitPass {
		res.ExitCode = code
		return res
	}

	waiver, code := o.reviewDecision(ctx, langs, res)
	if code != ExitPass {
		res.ExitCode = code
		return res
	}

	if code := o.runLanes(ctx, files, langs, res); code != ExitPass {
		res.ExitCode = code
		return res
	}

	att, code := o.writeAttestation(ctx, waiver, res)
	if code != ExitPass {
		res.ExitCode = code
		return res
	}
	res.Attestation = att
	return res
}

func (o Options) runLanes(ctx context.Context, files, langs []string, res *Result) int {
	for _, lang := range langs {
		var laneCode int
		switch lang {
		case "go":
			laneCode = o.laneGo(ctx, files, res)
		case "python":
			laneCode = o.lanePython(ctx, files, res)
		case "ts", "js":
			laneCode = o.laneNode(ctx, files, res)
		case "rust":
			laneCode = o.laneRust(ctx, files, res)
		}
		if laneCode != ExitPass {
			return laneCode
		}
	}
	return ExitPass
}

func (o Options) reviewDecision(ctx context.Context, langs []string, res *Result) (waiver string, code int) {
	refused := ""
	if len(res.reviewRuns) == 0 {
		waived, why := o.reviewWaiver(ctx)
		if waived != "" {
			res.log("reviewers not required: %s", waived)
			return commentOnlyWaiver, ExitPass
		}
		refused = why
	}
	if !o.requiredReviewSatisfied(o.listedChange(ctx), langs, res) {
		if refused != "" {
			res.log("no review waiver: %s", refused)
		}
		return "", ExitFail
	}
	return "", ExitPass
}

func (o Options) changedFiles(ctx context.Context, res *Result) ([]string, int) {
	var raw string
	if strings.TrimSpace(o.Files) != "" {
		if code := o.refuseUnlistedFiles(ctx, strings.Fields(o.Files), res); code != ExitPass {
			return nil, code
		}
		raw = strings.Join(strings.Fields(o.Files), "\n")
	} else {
		out, _, code, err := sysexec.Capture(ctx, o.Runner, o.RepoRoot, "git", "diff", "--name-only", "HEAD")
		if err != nil || code > 1 {
			res.log("git diff --name-only HEAD failed")
			return nil, ExitGitFatal
		}
		raw = out
	}
	var files []string
	for _, line := range strings.Split(raw, "\n") {
		if s := strings.TrimSpace(line); s != "" {
			files = append(files, s)
		}
	}
	if len(files) == 0 {
		res.log("no changed tracked files vs HEAD — nothing to gate (stage your changes first).")
		return nil, ExitFail
	}
	return files, ExitPass
}

func (o Options) refuseUnlistedFiles(ctx context.Context, files []string, res *Result) int {
	listed, err := o.changeListing(ctx)
	if err != nil {
		res.log("%v", err)
		return ExitGitFatal
	}
	code := ExitPass
	for _, path := range files {
		if slices.Contains(listed, path) {
			continue
		}
		code = ExitBadArgs
		if strings.Contains(path, ",") {
			res.log("--files path %q is not in the change: --files takes a %s", path, FilesFormat)
			continue
		}
		res.log("--files path %q is not in the change", path)
	}
	return code
}

func detectLangs(files []string) []string {
	seen := map[string]bool{}
	for _, f := range files {
		i := strings.LastIndex(f, ".")
		if i < 0 {
			continue
		}
		ext := f[i+1:]
		var lang string
		switch ext {
		case "go":
			lang = "go"
		case "py":
			lang = "python"
		case "ts", "tsx":
			lang = "ts"
		case "js", "jsx", "mjs", "cjs":
			lang = "js"
		case "rs":
			lang = "rust"
		default:
			continue
		}
		seen[lang] = true
	}
	langs := make([]string, 0, len(seen))
	for l := range seen {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	return langs
}

func filesWithExt(files []string, ext string) []string {
	var out []string
	suffix := "." + ext
	for _, f := range files {
		if strings.HasSuffix(f, suffix) {
			out = append(out, f)
		}
	}
	return out
}

func (o Options) attestPath() string {
	dir := o.AttestDir
	if dir == "" {
		dir = filepath.Join(o.RepoRoot, AttestDirName)
	}
	return filepath.Join(dir, "attestation.json")
}

func (o Options) have(tool string) bool {
	for _, t := range strings.Fields(o.ForceMissing) {
		if t == tool {
			return false
		}
	}
	_, err := o.lookPath(tool)
	return err == nil
}

func (o Options) ensureTool(tool, install, manual string, res *Result) int {
	if o.have(tool) {
		return ExitPass
	}
	if install == "" || o.NoInstall {
		res.log("missing '%s' (not auto-installable here). Install manually: %s", tool, manual)
		return ExitToolMissing
	}
	switch o.TestInstall {
	case "ok":
		return ExitPass
	case "fail":
		res.log("auto-install of '%s' FAILED. Install manually: %s", tool, manual)
		return ExitToolMissing
	default:
		res.log("missing '%s' — install it, then re-run. Install: %s", tool, manual)
		return ExitToolMissing
	}
}

func (o Options) writeAttestation(ctx context.Context, waiver string, res *Result) (*Attestation, int) {
	sum, err := treestate.SHA(ctx, o.Runner, o.RepoRoot, o.Env)
	if err != nil {
		res.log("cannot compute tree SHA")
		return nil, ExitGitFatal
	}
	tool := o.hasherName()
	if tool == "" {
		res.log("no shasum/sha256sum available to stamp the attestation")
		return nil, ExitGitFatal
	}
	att := &Attestation{
		TreeStateSHA: sum,
		TS:           o.Now().UTC().Format("2006-01-02T15:04:05Z"),
		ChecksPassed: res.ChecksPassed,
		ReviewersRun: splitReviewers(o.Reviewers),
		ReviewWaiver: waiver,
		ReviewRuns:   res.reviewRuns,
		Tool:         tool,
	}
	if code := o.writeReviewRecord(att, res); code != ExitPass {
		return nil, code
	}
	body, err := att.Marshal()
	if err == nil {
		err = atomicwrite.Bytes(o.attestPath(), body)
	}
	if err != nil {
		res.log("cannot write attestation: %v", err)
		return nil, ExitGitFatal
	}
	res.log("PASS — attestation written (%s)", att.TreeStateSHA)
	return att, ExitPass
}

func (o Options) hasherName() string {
	if o.have("shasum") {
		return "shasum"
	}
	if o.have("sha256sum") {
		return "sha256sum"
	}
	return ""
}

func (r *Result) pass(check string) { r.ChecksPassed = append(r.ChecksPassed, check) }

func (o Options) runCmd(ctx context.Context, dir, name string, args ...string) (string, bool) {
	out, errOut, code, err := sysexec.Capture(ctx, o.Runner, dir, name, args...)
	if err != nil {
		return strings.TrimSpace(out + "\n" + errOut + "\n" + err.Error()), false
	}
	return strings.TrimSpace(out + "\n" + errOut), code == 0
}
