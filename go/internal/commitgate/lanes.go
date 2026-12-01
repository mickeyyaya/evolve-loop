package commitgate

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/covchanged"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

var nodeExts = []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"}

const defaultLintBudget = 10 * time.Minute

func (o Options) budgeted() Options {
	o.Runner = lanebudget.Runner(o.Runner)
	return o
}

func lookPathDefault(tool string) (string, error) { return exec.LookPath(tool) }

func (o Options) lintBudget() time.Duration {
	if o.LintBudget > 0 {
		return o.LintBudget
	}
	return defaultLintBudget
}

func LintPackages(ctx context.Context, moduleDir string, pkgs []string) (findings string, err error) {
	return Options{Runner: lanebudget.Runner(sysexec.DefaultRunner)}.lintPackages(ctx, moduleDir, pkgs)
}

func (o Options) lintPackages(ctx context.Context, moduleDir string, pkgs []string) (string, error) {
	budget := o.lintBudget()
	lintCtx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	stdout, stderr, code, err := sysexec.Capture(lintCtx, o.Runner, moduleDir, "golangci-lint", append([]string{"run", "--allow-serial-runners"}, pkgs...)...)
	out := strings.TrimSpace(stdout + "\n" + stderr)
	switch {
	case errors.Is(lintCtx.Err(), context.DeadlineExceeded):
		return out, fmt.Errorf("%w (budget %s)", core.ErrLintLockWait, budget)
	case errors.Is(err, exec.ErrNotFound):
		return out, fmt.Errorf("%w: %v", core.ErrLintToolMissing, err)
	case err != nil:
		return out, fmt.Errorf("golangci-lint did not run: %w", err)
	case code == 1:
		return cmp.Or(out, "golangci-lint exited 1 and printed nothing"), nil
	case code != 0:
		return out, fmt.Errorf("golangci-lint failed with exit %d", code)
	}
	return "", nil
}

func (o Options) runGolangciLint(ctx context.Context, mod string, pkgs []string, res *Result) bool {
	findings, err := o.lintPackages(ctx, mod, pkgs)
	switch {
	case errors.Is(err, core.ErrLintLockWait):
		res.log("golangci-lint waited %s for another run's lock or its own lint, and was stopped\n%s", o.lintBudget(), findings)
		return false
	case err != nil:
		res.log("golangci-lint failed\n%s\n%v", findings, err)
		return false
	case findings != "":
		res.log("golangci-lint failed\n%s", findings)
		return false
	}
	return true
}

func (o Options) fileExists(rel string) bool {
	_, err := os.Stat(filepath.Join(o.RepoRoot, rel))
	return err == nil
}

func (o Options) existingFilesWithExt(files []string, ext string) []string {
	var out []string
	for _, f := range filesWithExt(files, ext) {
		if o.fileExists(f) {
			out = append(out, f)
		}
	}
	return out
}

func (o Options) findUp(rel, marker string) string {
	root := filepath.Clean(o.RepoRoot)
	for d := filepath.Dir(filepath.Join(root, rel)); ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, marker)); err == nil {
			return d
		}
		if d == root || d == filepath.Dir(d) {
			return ""
		}
	}
}

func (o Options) laneGo(ctx context.Context, files []string, res *Result) int {
	gofiles := o.existingFilesWithExt(files, "go")
	if len(gofiles) == 0 {
		return ExitPass
	}
	if code := o.ensureTool("go", "", "install Go from https://go.dev/dl", res); code != ExitPass {
		return code
	}

	if code := o.checkGofmt(ctx, gofiles, res); code != ExitPass {
		return code
	}

	byMod, inModule, code := o.goPackagesByModule(gofiles, res)
	if code != ExitPass || !inModule {
		return code
	}
	mods := make([]string, 0, len(byMod))
	for m := range byMod {
		mods = append(mods, m)
	}
	sort.Strings(mods)

	glc, covered := false, len(mods) > 0
	for _, mod := range mods {
		pkgs := byMod[mod]
		sort.Strings(pkgs)
		if out, ok := o.runCmd(ctx, mod, "go", append([]string{"vet"}, pkgs...)...); !ok {
			res.log("go vet failed in %s\n%s", mod, out)
			return ExitFail
		}
		if o.have("golangci-lint") {
			if !o.runGolangciLint(ctx, mod, pkgs, res) {
				return ExitFail
			}
			glc = true
		}
		measured, code := o.testModule(ctx, mod, pkgs, res)
		if code != ExitPass {
			return code
		}
		covered = covered && measured
	}
	recordGoChecks(res, glc, covered)
	return o.runRepoContract(ctx, res)
}

func coverTestArgs(profile string, pkgs []string) []string {
	args := []string{"test"}
	if profile != "" {
		args = append(args, "-coverprofile="+profile)
		args = append(args, covchanged.TagFlags(covchanged.DefaultTags)...)
	}
	return append(args, pkgs...)
}

func (o Options) testModule(ctx context.Context, mod string, pkgs []string, res *Result) (bool, int) {
	profile, cleanup := o.coverProfile(res)
	defer cleanup()
	if out, ok := o.budgeted().runCmd(ctx, mod, "go", coverTestArgs(profile, pkgs)...); !ok {
		res.log("go test failed in %s\n%s", mod, out)
		return false, ExitFail
	}
	if profile == "" {
		return false, ExitPass
	}
	scope := CoverScope{ModuleDir: mod, Base: "HEAD", Profile: profile, Packages: pkgs, Tags: covchanged.DefaultTags}
	return o.checkCoverChanged(ctx, scope, res)
}

func recordGoChecks(res *Result, glc, covered bool) {
	res.pass("go:vet")
	if glc {
		res.pass("go:golangci-lint")
	}
	res.pass("go:test")
	if covered {
		res.pass("go:cover-changed")
	}
}

func (o Options) runRepoContract(ctx context.Context, res *Result) int {
	if o.RepoContract == nil {
		return ExitPass
	}
	refusals, err := o.RepoContract(ctx, o.RepoRoot)
	for _, refusal := range refusals {
		res.log("go: %s", refusal)
	}
	if err != nil {
		res.log("go: repo-contract pack: %v", err)
	}
	if len(refusals) > 0 || err != nil {
		return ExitFail
	}
	res.pass("go:repo-contract")
	return ExitPass
}

func (o Options) rel(base, target string) (string, error) {
	if o.relPath != nil {
		return o.relPath(base, target)
	}
	return filepath.Rel(base, target)
}

func (o Options) goPackagesByModule(gofiles []string, res *Result) (map[string][]string, bool, int) {
	type pkgKey struct{ mod, pkg string }
	keySet := map[pkgKey]bool{}
	inModule := false
	for _, f := range gofiles {
		mod := o.findUp(f, "go.mod")
		if mod == "" {
			res.log("go: %s is outside every Go module: gofmt-checked, not built", f)
			continue
		}
		inModule = true
		fdir := filepath.Dir(filepath.Join(o.RepoRoot, f))
		rel, err := o.rel(mod, fdir)
		if err != nil {
			res.log("go: cannot relativize %s", f)
			return nil, true, ExitFail
		}
		relPkg := "./" + rel
		if rel == "." {
			relPkg = "./."
		}
		if strings.HasPrefix(relPkg, "./acs/") {
			continue
		}
		keySet[pkgKey{mod, relPkg}] = true
	}
	byMod := map[string][]string{}
	for k := range keySet {
		byMod[k.mod] = append(byMod[k.mod], k.pkg)
	}
	return byMod, inModule, ExitPass
}

func (o Options) checkGofmt(ctx context.Context, gofiles []string, res *Result) int {
	var unformatted []string
	for _, f := range gofiles {
		out, ok := o.runCmd(ctx, o.RepoRoot, "gofmt", "-s", "-l", filepath.Join(o.RepoRoot, f))
		if !ok {
			res.log("go: gofmt -s -l could not check %s\n%s", f, out)
			return ExitFail
		}
		if strings.TrimSpace(out) != "" {
			unformatted = append(unformatted, f)
		}
	}
	if len(unformatted) > 0 {
		res.log("go: gofmt -s needs: %s", strings.Join(unformatted, " "))
		return ExitFail
	}
	res.pass("go:gofmt")
	return ExitPass
}

func (o Options) lanePython(ctx context.Context, files []string, res *Result) int {
	pyfiles := o.existingFilesWithExt(files, "py")
	if len(pyfiles) == 0 {
		return ExitPass
	}
	if code := o.ensureTool("ruff", "python3 -m pip install --user ruff", "pip install ruff", res); code != ExitPass {
		return code
	}
	args := make([]string, 0, len(pyfiles)+1)
	args = append(args, "check")
	for _, f := range pyfiles {
		args = append(args, filepath.Join(o.RepoRoot, f))
	}
	if out, ok := o.runCmd(ctx, o.RepoRoot, "ruff", args...); !ok {
		res.log("ruff failed\n%s", out)
		return ExitFail
	}
	res.pass("python:ruff")

	var tests []string
	for _, f := range pyfiles {
		if isPyTest(f) {
			tests = append(tests, filepath.Join(o.RepoRoot, f))
		}
	}
	if len(tests) > 0 {
		if code := o.ensureTool("pytest", "python3 -m pip install --user pytest", "pip install pytest", res); code != ExitPass {
			return code
		}
		if out, ok := o.runCmd(ctx, o.RepoRoot, "pytest", append([]string{"-q"}, tests...)...); !ok {
			res.log("pytest failed\n%s", out)
			return ExitFail
		}
		res.pass("python:pytest")
	}
	return ExitPass
}

func isPyTest(path string) bool {
	base := path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		base = path[i+1:]
	}
	if !strings.HasSuffix(base, ".py") {
		return false
	}
	stem := strings.TrimSuffix(base, ".py")
	return strings.HasPrefix(stem, "test_") || strings.HasSuffix(stem, "_test")
}

func (o Options) laneNode(ctx context.Context, files []string, res *Result) int {
	var nfiles []string
	for _, f := range files {
		if slices.ContainsFunc(nodeExts, func(ext string) bool { return strings.HasSuffix(f, ext) }) && o.fileExists(f) {
			nfiles = append(nfiles, f)
		}
	}
	if len(nfiles) == 0 {
		return ExitPass
	}
	var name string
	var prefix []string
	switch {
	case o.have("eslint"):
		name = "eslint"
	case o.have("npx"):
		name, prefix = "npx", []string{"eslint"}
	default:
		res.log("eslint/npx absent. Install manually: npm install")
		return ExitToolMissing
	}
	args := append(append([]string{}, prefix...), nfiles...)
	if out, ok := o.runCmd(ctx, o.RepoRoot, name, args...); !ok {
		res.log("eslint failed\n%s", out)
		return ExitFail
	}
	res.pass("node:eslint")
	return ExitPass
}

func (o Options) laneRust(ctx context.Context, files []string, res *Result) int {
	rfiles := o.existingFilesWithExt(files, "rs")
	if len(rfiles) == 0 {
		return ExitPass
	}
	if code := o.ensureTool("cargo", "", "install Rust via https://rustup.rs", res); code != ExitPass {
		return code
	}
	seen := map[string]bool{}
	var crates []string
	for _, f := range rfiles {
		md := o.findUp(f, "Cargo.toml")
		if md == "" || seen[md] {
			continue
		}
		seen[md] = true
		crates = append(crates, md)
	}
	sort.Strings(crates)
	for _, md := range crates {
		if out, ok := o.runCmd(ctx, md, "cargo", "fmt", "--check"); !ok {
			res.log("cargo checks failed in %s\n%s", md, out)
			return ExitFail
		}
		if out, ok := o.runCmd(ctx, md, "cargo", "clippy", "--", "-D", "warnings"); !ok {
			res.log("cargo checks failed in %s\n%s", md, out)
			return ExitFail
		}
		if out, ok := o.runCmd(ctx, md, "cargo", "test"); !ok {
			res.log("cargo checks failed in %s\n%s", md, out)
			return ExitFail
		}
	}
	if len(crates) > 0 {
		res.pass("rust:fmt")
		res.pass("rust:clippy")
		res.pass("rust:test")
	}
	return ExitPass
}
