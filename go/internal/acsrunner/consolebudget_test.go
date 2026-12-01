package acsrunner

import (
	"context"
	"io"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
)

func TestRunIn_AContextWithKRunsGoTestAtKAndASiblingWithNoKKeepsTheLaneShare(t *testing.T) {
	t.Setenv(ipcenv.FleetWidthKey, "4")
	t.Setenv(ipcenv.FleetLiveWidthKey, "")
	var args, env []string
	withCommander(func(_ context.Context, got []string, a ...string) (io.ReadCloser, func() error, error) {
		args, env = a, got
		return &closingReader{strings.NewReader("")}, func() error { return nil }, nil
	}, func() {
		_, _ = RunIn(lanebudget.WithProcs(context.Background(), 6), "/tree/go", 1, "./acs/cycle1")
	})
	want := []string{"go", "-C", "/tree/go", "test", "-p", "6", "-parallel", "6", "-json", "-count=1", "./acs/cycle1"}
	if !slices.Equal(args, want) || !slices.Contains(env, "GOMAXPROCS=6") {
		t.Errorf("RunIn with k 6 ran %q (GOMAXPROCS=6 in env: %v), want %q and GOMAXPROCS=6", args, slices.Contains(env, "GOMAXPROCS=6"), want)
	}
	withCommander(func(_ context.Context, got []string, a ...string) (io.ReadCloser, func() error, error) {
		args, env = a, got
		return &closingReader{strings.NewReader("")}, func() error { return nil }, nil
	}, func() {
		_, _ = RunIn(context.Background(), "/tree/go", 1, "./acs/cycle1")
	})
	lane := strconv.Itoa(lanebudget.Procs(runtime.NumCPU(), 4))
	if !slices.Contains(args, lane) || !slices.Contains(env, "GOMAXPROCS="+lane) {
		t.Errorf("RunIn with no k ran %q (lane GOMAXPROCS in env: %v), want the lane share %s", args, slices.Contains(env, "GOMAXPROCS="+lane), lane)
	}
}
