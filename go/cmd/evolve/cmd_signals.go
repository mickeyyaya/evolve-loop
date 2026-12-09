package main

import (
	"context"
	"fmt"
	"github.com/mickeyyaya/evolve-loop/go/cmd/evolve/cmdutil"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	_ "github.com/mickeyyaya/evolve-loop/go/internal/isolation"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/skillcheck"
)

const (
	signalCodesBegin = "<!-- GENERATED:signal-codes BEGIN — do not edit by hand; run `evolve signals codes generate` -->"
	signalCodesEnd   = "<!-- GENERATED:signal-codes END -->"
	signalsTailUsage = "evolve signals tail [--cycle N | --channel NAME] [--kind K[,K...]] [--code C[,C...]] [--follow] [--json] [--project-root P]"
)

func runSignals(args []string, _ io.Reader, stdout, stderr io.Writer) int {
	if len(args) >= 1 && args[0] == "tail" {
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		root, rest, ok := cmdutil.TakeProjectRoot(args[1:])
		if !ok {
			fmt.Fprintln(stderr, "usage: "+signalsTailUsage)
			return cliExitUsage
		}
		return runSignalsTail(ctx, rest, tailEnv{ProjectRoot: root}, stdout, stderr)
	}
	if len(args) < 2 || args[0] != "codes" {
		fmt.Fprintln(stderr, "usage: evolve signals codes <generate|check> | "+signalsTailUsage)
		return 10
	}
	flagRoot, rest, found, ok := cmdutil.TakeFlagValue(args, "--project-root")
	if !ok || len(rest) < 2 {
		fmt.Fprintln(stderr, "usage: evolve signals codes <generate|check> [--project-root P]")
		return 10
	}
	args = rest
	explicit := ""
	if found {
		explicit = paths.AbsoluteRoot("--project-root", flagRoot, nil)
	}
	docPath := filepath.Join(signalDocRoot(explicit), "docs", "architecture", "signal-codes.md")
	switch args[1] {
	case "generate":
		return signalCodesRun(docPath, true, stdout, stderr)
	case "check":
		return signalCodesRun(docPath, false, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown subcommand %q (want generate|check)\n", args[1])
		return 10
	}
}

func signalCodesRun(docPath string, write bool, stdout, stderr io.Writer) int {
	doc, err := os.ReadFile(docPath)
	if err != nil {
		fmt.Fprintf(stderr, "read %s: %v\n", docPath, err)
		return 1
	}
	block := signalCodesBegin + "\n\n" + signalcenter.RenderCodes() + signalCodesEnd
	next, err := skillcheck.SpliceMarkedRegion(string(doc), block, signalCodesBegin, signalCodesEnd, "")
	if err != nil {
		fmt.Fprintf(stderr, "splice %s: %v\n", docPath, err)
		return 1
	}
	count := registeredCodeCount()
	if write {
		if next == string(doc) {
			fmt.Fprintf(stdout, "signals: codes up to date (%d codes)\n", count)
			return 0
		}
		if werr := os.WriteFile(docPath, []byte(next), 0o644); werr != nil {
			fmt.Fprintf(stderr, "write %s: %v\n", docPath, werr)
			return 1
		}
		fmt.Fprintf(stdout, "signals: regenerated %d codes in %s\n", count, docPath)
		return 0
	}
	if next != string(doc) {
		fmt.Fprintf(stderr, "signals: %s is stale vs the code registry — run `evolve signals codes generate`\n", docPath)
		return 2
	}
	fmt.Fprintf(stdout, "signals: %d codes in sync\n", count)
	return 0
}

func signalDocRoot(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if root, err := resolveRepoRoot(""); err == nil && root != "" {
		return root
	}
	cwd, _ := os.Getwd()
	return cwd
}

func registeredCodeCount() int {
	n := 0
	for _, docs := range signalcenter.RegisteredCodes() {
		n += len(docs)
	}
	return n
}

func init() {
	registerVerb(subcommand{Name: "signals", Summary: "Signal Center: signals codes generate | check (signal-codes.md)", Group: "inspect", Run: runSignals})
}
