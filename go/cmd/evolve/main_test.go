package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/mickeyyaya/evolve-loop/go/internal/derived"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/dispatchcred"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/gotooltest"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/looppreflight"
	"github.com/mickeyyaya/evolve-loop/go/internal/practicewatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/testhost"
	"github.com/mickeyyaya/evolve-loop/go/internal/tmuxtest"
	"github.com/mickeyyaya/evolve-loop/go/internal/usageevidence"
)

var cellBinRoot string

func fixedCellBinRoot() (string, error) { return cellBinRoot, nil }

func TestMain(m *testing.M) {
	restoreHostState, err := testhost.IsolateHostState()
	if err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: %v\n", err)
		os.Exit(1)
	}
	restore, err := gittest.IsolateHostCredentials()
	if err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: isolate host credentials: %v\n", err)
		os.Exit(1)
	}
	for _, name := range ipcenv.CellMarkers() {
		if err := os.Unsetenv(name); err != nil {
			fmt.Fprintf(os.Stderr, "TestMain: unset %s: %v\n", name, err)
			os.Exit(1)
		}
	}
	derivedRunner = func(string) derived.Generator { return func(context.Context, ...string) error { return nil } }
	disableWorkspaceGuardForTest = true
	cycleStartDiskUsageFn = func(string) (looppreflight.DiskUsage, error) {
		return looppreflight.DiskUsage{FreeBytes: 90 << 30, TotalBytes: 100 << 30}, nil
	}
	runLoopPreflightFn = func(loopConfig, io.Writer) looppreflight.Result {
		return looppreflight.Result{}
	}
	cliUpdateWiringFn = func(string, io.Writer) cliUpdateWiring {
		return cliUpdateWiring{now: time.Now}
	}
	practiceWatchAtBoundary = func(context.Context, string, io.Writer) (practicewatch.Report, error) {
		return practicewatch.Report{}, nil
	}
	practiceDefaultSources = func() []practicewatch.Source { return nil }
	usageEvidenceFn = func(string, string, io.Writer) usageevidence.Explain { return nil }
	attachRootEventsFn = func(c *signalcenter.Center, _, _ string, _ io.Writer) func() { return c.Flush }
	clihealthUsagePaneFn = func(string) (func(context.Context, string) (string, error), func()) {
		return func(context.Context, string) (string, error) { return "", errors.New("no CLI is launched in tests") }, func() {}
	}
	if err := gotooltest.LimitProcess(); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: %v\n", err)
		os.Exit(1)
	}
	tmuxTmp, err := os.MkdirTemp("/tmp", "evtmux")
	if err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: isolate TMUX_TMPDIR: %v\n", err)
		os.Exit(1)
	}
	if err := os.Setenv("TMUX_TMPDIR", tmuxTmp); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: set TMUX_TMPDIR: %v\n", err)
		os.Exit(1)
	}
	if err := os.Unsetenv("TMUX"); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: unset TMUX: %v\n", err)
		os.Exit(1)
	}
	codexHome, err := os.MkdirTemp("", "evcodexhome")
	if err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: isolate CODEX_HOME: %v\n", err)
		os.Exit(1)
	}
	if err := os.Setenv("CODEX_HOME", codexHome); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: set CODEX_HOME: %v\n", err)
		os.Exit(1)
	}
	usageDir, err := os.MkdirTemp("", "evcodeusage")
	if err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: isolate the code usage log: %v\n", err)
		if rmErr := os.RemoveAll(tmuxTmp); rmErr != nil {
			fmt.Fprintf(os.Stderr, "TestMain: remove %s: %v\n", tmuxTmp, rmErr)
		}
		os.Exit(1)
	}
	codeUsageCacheDir = func() (string, error) { return usageDir, nil }
	defaultDispatchGate = dispatchGate{open: func() (dispatchcred.Store, error) {
		return dispatchcred.Store{Dir: filepath.Join(usageDir, "dispatch")}, nil
	}}
	cellBinDir, err := os.MkdirTemp("", "evcmdcellbin")
	if err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: isolate cell-bin: %v\n", err)
		os.Exit(1)
	}
	cellBinRoot = cellBinDir
	code := tmuxtest.Main(m)
	if err := os.RemoveAll(cellBinDir); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: remove %s: %v\n", cellBinDir, err)
	}
	if err := os.RemoveAll(codexHome); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: remove %s: %v\n", codexHome, err)
	}
	if err := os.RemoveAll(usageDir); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: remove %s: %v\n", usageDir, err)
	}
	if err := builtBinaries.Close(); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: remove the built binaries: %v\n", err)
	}
	if err := os.RemoveAll(tmuxTmp); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: remove %s: %v\n", tmuxTmp, err)
	}
	if err := gittest.RemoveTemplates(); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: remove git templates: %v\n", err)
	}
	if err := restore(); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: restore host credentials: %v\n", err)
	}
	if err := restoreHostState(); err != nil {
		fmt.Fprintf(os.Stderr, "TestMain: restore host state: %v\n", err)
	}
	os.Exit(code)
}
