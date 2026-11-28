package gccmd

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/hostsentinel"
)

const midWaveErrorTail = 400

type MidWaveOutcome struct {
	Skipped string
	Err     string
	Freed   int64
	After   hostsentinel.Sample
}

type MidWaveRun struct {
	Root     string
	Budget   time.Duration
	Lease    func(root string, wait time.Duration, stderr io.Writer) (func(), int)
	RunCache func(ctx context.Context, stdout, stderr io.Writer) int
	Free     func() (uint64, string, error)
	CacheDir func(ctx context.Context) (string, error)
	Measure  func(ctx context.Context, dir string) (int64, error)
}

func (m MidWaveRun) Run(ctx context.Context) MidWaveOutcome {
	release, rc := m.Lease(m.Root, 0, io.Discard)
	if rc != exitOK {
		return MidWaveOutcome{Skipped: "gc_lease_held"}
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, m.Budget)
	defer cancel()
	before, _, err := m.Free()
	if err != nil {
		return MidWaveOutcome{Err: fmt.Sprintf("free disk before the run: %v", err)}
	}
	var stdout, stderr bytes.Buffer
	rc = m.RunCache(ctx, &stdout, &stderr)
	if rc != 0 || ctx.Err() != nil {
		return MidWaveOutcome{Err: failureText(ctx, &stderr)}
	}
	return m.afterRun(ctx, before)
}

func failureText(ctx context.Context, stderr *bytes.Buffer) string {
	text := strings.TrimSpace(stderr.String())
	if len(text) > midWaveErrorTail {
		text = text[len(text)-midWaveErrorTail:]
	}
	if err := ctx.Err(); err != nil {
		text = fmt.Sprintf("the run stopped (%v): %s", err, text)
	}
	return "the cache scope failed: " + text
}

func (m MidWaveRun) afterRun(ctx context.Context, before uint64) MidWaveOutcome {
	after, path, err := m.Free()
	if err != nil {
		return MidWaveOutcome{Err: fmt.Sprintf("free disk after the run: %v", err)}
	}
	dir, err := m.CacheDir(ctx)
	if err != nil {
		return MidWaveOutcome{Err: fmt.Sprintf("go cache dir after the run: %v", err)}
	}
	size, err := m.Measure(ctx, dir)
	if err != nil {
		return MidWaveOutcome{Err: fmt.Sprintf("go cache size after the run: %v", err)}
	}
	return MidWaveOutcome{
		Freed: int64(after) - int64(before),
		After: hostsentinel.Sample{FreeBytes: after, Path: path, CacheBytes: size, CacheRead: true},
	}
}
