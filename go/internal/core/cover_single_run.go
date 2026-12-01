package core

import (
	"context"
	"errors"
	"fmt"
	"go/build"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const CodeCoverSingleRunShadow signalcenter.Code = "BUILD_COVER_SINGLE_RUN_SHADOW"

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleBuild, CodeCoverSingleRunShadow, "at cover_changed.single_run shadow, a changed package passed the cover run and enforce would skip its plain run; fields.package, cover and plain hold the two verdicts, disagree is true when they differ, would_skip_plain is true")
}

type coverRun struct {
	stage   config.Stage
	profile string
	covered map[string]bool
	plumbed plumbedPlain
}

type plumbedPlain struct {
	ran   map[string]bool
	fails []selfCheckFailure
}

func (r coverRun) release() {
	if r.profile != "" {
		_ = os.RemoveAll(filepath.Dir(r.profile))
	}
}

func (r coverRun) cuts(pkg string) bool {
	return r.stage == config.StageEnforce && r.covered[pkg]
}

func (r coverRun) reuses(pkg string) bool {
	return r.stage == config.StageEnforce && r.plumbed.ran[pkg]
}

func (r coverRun) plainTodo(pkgs []string) []string {
	return slices.DeleteFunc(slices.Clone(pkgs), func(pkg string) bool { return r.cuts(pkg) || r.reuses(pkg) })
}

func (r coverRun) plumbedFails(pkgs []string) []selfCheckFailure {
	var out []selfCheckFailure
	for _, f := range r.plumbed.fails {
		if slices.Contains(pkgs, f.Pkg) && r.reuses(f.Pkg) {
			out = append(out, f)
		}
	}
	return out
}

func (r coverRun) splitCut(pkgs []string) (cut, own []string) {
	for _, pkg := range pkgs {
		if r.cuts(pkg) {
			cut = append(cut, pkg)
		} else {
			own = append(own, pkg)
		}
	}
	return cut, own
}

func singleRunStage(projectRoot string, warn io.Writer) config.Stage {
	chosen := policy.Policy{}.CoverChangedConfig().SingleRun
	if projectRoot != "" {
		chosen = policy.LoadOrDefaults(filepath.Join(projectRoot, ".evolve", "policy.json"), warn).CoverChangedConfig().SingleRun
	}
	return chosen.Stage()
}

func coveredPackages(moduleDir string, pkgs []string) map[string]bool {
	covered := map[string]bool{}
	for _, pkg := range pkgs {
		dir := filepath.Join(moduleDir, filepath.FromSlash(strings.TrimPrefix(pkg, "./")))
		if coveredUnderTags(dir, packageCoverTags(pkg)) {
			covered[pkg] = true
		}
	}
	return covered
}

func coveredUnderTags(dir string, tags []string) bool {
	plain, ok := buildFileSet(dir, nil)
	if !ok {
		return false
	}
	tagged, ok := buildFileSet(dir, tags)
	if !ok {
		return false
	}
	for file := range plain {
		if !tagged[file] {
			return false
		}
	}
	return true
}

func buildFileSet(dir string, tags []string) (map[string]bool, bool) {
	ctxt := build.Default
	ctxt.BuildTags = tags
	pkg, err := ctxt.ImportDir(dir, 0)
	var noGo *build.NoGoError
	if err != nil && !errors.As(err, &noGo) {
		return nil, false
	}
	files := map[string]bool{}
	for _, list := range [][]string{pkg.GoFiles, pkg.CgoFiles, pkg.TestGoFiles, pkg.XTestGoFiles} {
		for _, name := range list {
			files[name] = true
		}
	}
	return files, true
}

func (in ReviewInput) recordSingleRun(pkgs []string, red func(pkg string) bool) {
	if in.cover.stage != config.StageShadow {
		return
	}
	for _, pkg := range pkgs {
		if in.cover.covered[pkg] {
			in.emitSingleRunShadow(pkg, red(pkg))
		}
	}
}

func (in ReviewInput) emitSingleRunShadow(pkg string, plainRed bool) {
	plain := "green"
	if plainRed {
		plain = "red"
	}
	in.Signals.Emit(signalcenter.Event{
		Cycle: in.Cycle, RunID: in.RunID, Phase: string(PhaseBuild),
		Module: signalcenter.ModuleBuild, Origin: "ReviewInput.emitSingleRunShadow", Kind: signalcenter.KindGateCorrected,
		Severity: signalcenter.SeverityInfo, Code: CodeCoverSingleRunShadow,
		Reason: "shadow: enforce would skip the plain run of " + pkg + ", whose cover run was green; its plain run was " + plain,
		Fields: map[string]string{"package": pkg, "cover": "green", "plain": plain, "disagree": strconv.FormatBool(plainRed), "would_skip_plain": "true"},
	})
}

func coverFuncReport(ctx context.Context, moduleDir, profile string) (string, error) {
	cmd := sysexec.Command(ctx, "go", "tool", "cover", "-func="+profile)
	cmd.Dir = moduleDir
	cmd.Env = ipcenv.Scrub(os.Environ())
	report, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go tool cover: %w", err)
	}
	path := filepath.Join(filepath.Dir(profile), "cover.func.txt")
	return path, os.WriteFile(path, report, 0o644)
}

func redIn(fails []selfCheckFailure) func(pkg string) bool {
	return func(pkg string) bool {
		return slices.ContainsFunc(fails, func(f selfCheckFailure) bool { return f.Pkg == pkg })
	}
}

func (in ReviewInput) plainFailures(ctx context.Context, moduleDir string, plain []string) []selfCheckFailure {
	run := in.timedSelfCheck("plain", buildSelfCheckRunner)
	fails := in.retakeSelfCheckFailures(runBuildSelfCheck(ctx, moduleDir, in.cover.plainTodo(plain), run), func(pkg string) (string, bool) {
		return run(ctx, moduleDir, pkg)
	})
	return append(in.cover.plumbedFails(plain), in.laneFailures(ctx, fails)...)
}
