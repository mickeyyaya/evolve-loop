package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/channel"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/reader"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/wake"
)

func cmdBridgeWatch(args []string, stdout, stderr io.Writer) int {
	return bridgeWatchWith(newKernelWaiter, args, stdout, stderr)
}

func bridgeWatchWith(newWaiter func(*os.File) (reader.Waiter, error), args []string, stdout, stderr io.Writer) int {
	ws, agent := "", ""
	follow := false
	for _, a := range args {
		switch {
		case strings.HasPrefix(a, "--workspace="):
			ws = strings.TrimPrefix(a, "--workspace=")
		case strings.HasPrefix(a, "--agent="):
			agent = strings.TrimPrefix(a, "--agent=")
		case a == "--follow":
			follow = true
		case a == "--help" || a == "-h":
			fmt.Fprintln(stdout, "Usage: evolve bridge watch --workspace=DIR --agent=NAME [--follow]")
			return 0
		case strings.HasPrefix(a, "--"):
			fmt.Fprintf(stderr, "evolve bridge watch: unknown flag %q\n", a)
			return 10
		}
	}
	if ws == "" {
		fmt.Fprintln(stderr, "evolve bridge watch: --workspace is required")
		return 10
	}
	if agent == "" {
		fmt.Fprintln(stderr, "evolve bridge watch: --agent is required")
		return 10
	}

	if err := runBridgeWatchOnce(stdout, ws, agent); err != nil {
		fmt.Fprintf(stderr, "evolve bridge watch: %v\n", err)
		return 1
	}

	if !follow {
		return 0
	}

	output, _ := stdout.(*os.File)
	waiter, err := newWaiter(output)
	if err != nil {
		fmt.Fprintf(stderr, "evolve bridge watch: %v\n", err)
		return exitIO
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return runBridgeWatchFollow(ctx, waiter, stdout, stderr, ws, agent)
}

func runBridgeWatchOnce(w io.Writer, workspace, agent string) error {
	data, err := os.ReadFile(channel.FeedPath(workspace, agent))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, ln := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if ln == "" {
			continue
		}
		var e map[string]any
		if json.Unmarshal([]byte(ln), &e) != nil {
			continue
		}
		fmt.Fprintln(w, renderFeedLine(e))
	}
	return nil
}

func renderFeedLine(e map[string]any) string {
	kind, _ := e["kind"].(string)
	if kind == "" {
		kind = "unknown"
	}

	seqPrefix := ""
	if seqRaw, ok := e["seq"]; ok {
		switch v := seqRaw.(type) {
		case float64:
			seqPrefix = fmt.Sprintf("seq=%d ", int(v))
		case int:
			seqPrefix = fmt.Sprintf("seq=%d ", v)
		}
	}

	if kind == "correlation" {
		sub, corrID := "", ""
		if dataMap, ok := e["data"].(map[string]any); ok {
			sub, _ = dataMap["sub"].(string)
			corrID, _ = dataMap["corr_id"].(string)
		}
		return fmt.Sprintf("%scorrelation: %s corr_id=%s", seqPrefix, sub, corrID)
	}

	if dataMap, ok := e["data"].(map[string]any); ok {
		if text, ok := dataMap["text"].(string); ok && text != "" {
			const maxText = 120
			if len(text) > maxText {
				text = text[:maxText] + "…"
			}
			return fmt.Sprintf("%s%s %s", seqPrefix, kind, text)
		}
	}

	return fmt.Sprintf("%s%s", seqPrefix, kind)
}

func feedTargets(workspace, feedPath string) (wake.Targets, bool) {
	targets := wake.Targets{Dirs: []string{workspace}}
	if _, err := os.Stat(feedPath); err != nil {
		return targets, false
	}
	targets.Files = []string{feedPath}
	return targets, true
}

func runBridgeWatchFollow(ctx context.Context, waiter reader.Waiter, stdout, stderr io.Writer, workspace, agent string) int {
	feedPath := channel.FeedPath(workspace, agent)
	targets, feedArmed := feedTargets(workspace, feedPath)
	var offset int64
	if info, err := os.Stat(feedPath); err == nil {
		offset = info.Size()
	}
	if err := waiter.Arm(targets); err != nil {
		fmt.Fprintf(stderr, "evolve bridge watch: %v\n", err)
		return exitIO
	}
	for {
		if !feedArmed {
			if targets, feedArmed = feedTargets(workspace, feedPath); feedArmed {
				if err := waiter.Arm(targets); err != nil {
					fmt.Fprintf(stderr, "evolve bridge watch: %v\n", err)
					return exitIO
				}
			}
		}
		next, err := printFeedFrom(stdout, feedPath, offset)
		if err != nil {
			fmt.Fprintf(stderr, "evolve bridge watch: %v\n", err)
			return exitIO
		}
		offset = next
		if _, err := waiter.Wait(ctx, time.Time{}); err != nil {
			if ctx.Err() != nil {
				return 0
			}
			fmt.Fprintf(stderr, "evolve bridge watch: %v\n", err)
			return exitIO
		}
	}
}

func printFeedFrom(stdout io.Writer, feedPath string, offset int64) (int64, error) {
	f, err := os.Open(feedPath)
	if errors.Is(err, os.ErrNotExist) {
		return offset, nil
	}
	if err != nil {
		return offset, err
	}
	defer func() { _ = f.Close() }()
	fresh, err := io.ReadAll(io.NewSectionReader(f, offset, math.MaxInt64-offset))
	if err != nil {
		return offset, err
	}
	for _, ln := range strings.Split(strings.TrimRight(string(fresh), "\n"), "\n") {
		var entry map[string]any
		if json.Unmarshal([]byte(ln), &entry) == nil {
			fmt.Fprintln(stdout, renderFeedLine(entry))
		}
	}
	return offset + int64(len(fresh)), nil
}
