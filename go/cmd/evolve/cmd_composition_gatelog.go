package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
)

type composedGateLog struct {
	file   io.WriteCloser
	path   string
	run    io.Writer
	gate   string
	failed bool
}

func composedGateLogPath(site core.RecheckSite, gate string) string {
	return filepath.Join(paths.RunWorkspace(site.ProjectRoot, site.Cycle), "composed-gate-"+gate+".log")
}

func (g *composedGateLog) Write(p []byte) (int, error) {
	if !g.failed {
		if _, err := g.file.Write(p); err != nil {
			g.fail(err)
		}
	}
	return len(p), nil
}

func (g *composedGateLog) recordProcs(procs int) {
	value := "unset"
	if procs > 0 {
		value = strconv.Itoa(procs)
	}
	fmt.Fprintf(g, "GOMAXPROCS=%s\n", value)
}

func (g *composedGateLog) recordToolchain(version string) {
	if version != "" {
		fmt.Fprintf(g, "toolchain=%s\n", version)
	}
}

func (g *composedGateLog) recordCPU(cpu time.Duration) {
	fmt.Fprintf(g, "cpu=%s\n", cpu)
}

func (g *composedGateLog) fail(err error) {
	g.failed = true
	fmt.Fprintf(g.run, "[orchestrator] composed-tree gate %s log not written, its reds come from the output tail: %v\n", g.gate, err)
}

func (g *composedGateLog) close() {
	if err := g.file.Close(); err != nil {
		g.fail(err)
	}
}

func (g *composedGateLog) output(tail *tailWriter) string {
	if g == nil || g.failed {
		return tail.String()
	}
	full, err := os.ReadFile(g.path)
	if err != nil {
		fmt.Fprintf(g.run, "[orchestrator] composed-tree gate %s log not read, its reds come from the output tail: %v\n", g.gate, err)
		return tail.String()
	}
	return string(full)
}

func openComposedGateLog(ctx context.Context, log io.Writer, gate string) *composedGateLog {
	site, ok := core.RecheckSiteFrom(ctx)
	if !ok {
		return nil
	}
	path := composedGateLogPath(site, gate)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintf(log, "[orchestrator] composed-tree gate %s log not written: %v\n", gate, err)
		return nil
	}
	file, err := os.Create(path)
	if err != nil {
		fmt.Fprintf(log, "[orchestrator] composed-tree gate %s log not written: %v\n", gate, err)
		return nil
	}
	return &composedGateLog{file: file, path: path, run: log, gate: gate}
}
