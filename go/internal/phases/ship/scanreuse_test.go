package ship

import (
	"context"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestReuseScanOnSameTree_ReusesOnlyUnderAHeldWindow(t *testing.T) {
	t.Parallel()
	repo := gittest.Fixture(t)
	workspace := t.TempDir()
	scans := 0
	gate := ReuseScanOnSameTree(func(context.Context, string, string, string, string, io.Writer, func([]string)) error {
		scans++
		return nil
	}, signalcenter.New())
	run := func(ctx context.Context) error {
		return gate(ctx, "enforce", repo.Dir, "HEAD", workspace, io.Discard, nil)
	}
	lease, err := shipwindow.Acquire(context.Background(), t.TempDir(), shipwindow.Options{OwnerPID: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Release() })
	held := shipwindow.WithHeld(context.Background(), lease)

	for i, ctx := range []context.Context{context.Background(), context.Background(), held, held} {
		if err := run(ctx); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	if scans != 2 {
		t.Errorf("scans = %d, want 2: only the held runs after a green record reuse", scans)
	}
	if CodeScanReused != "SHIP_SCAN_REUSED" {
		t.Errorf("CodeScanReused = %q", CodeScanReused)
	}
}

func TestReuseScanOnSameTree_ARedScanReturnsItsErrorAndClearsTheRecord(t *testing.T) {
	t.Parallel()
	repo := gittest.Fixture(t)
	workspace := t.TempDir()
	red := errors.New("red")
	var next error
	gate := ReuseScanOnSameTree(func(context.Context, string, string, string, string, io.Writer, func([]string)) error {
		return next
	}, nil)
	if err := gate(context.Background(), "enforce", repo.Dir, "HEAD", workspace, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	next = red
	if err := gate(context.Background(), "enforce", repo.Dir, "HEAD", workspace, io.Discard, nil); !errors.Is(err, red) {
		t.Fatalf("err = %v, want red", err)
	}
	if got := recordedGreen(workspace + "/" + greenScanRecord); got != "" {
		t.Errorf("record after a red scan = %q, want empty", got)
	}
}

func TestReuseScanOnSameTree_ANilScanFallsBackToTheRepoContractGateAndANilCenterStillReuses(t *testing.T) {
	t.Parallel()
	repo := gittest.Fixture(t)
	workspace := t.TempDir()
	gate := ReuseScanOnSameTree(nil, nil)
	lease, err := shipwindow.Acquire(context.Background(), t.TempDir(), shipwindow.Options{OwnerPID: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lease.Release() })
	held := shipwindow.WithHeld(context.Background(), lease)
	for i := 0; i < 2; i++ {
		if err := gate(held, "off", repo.Dir, "HEAD", workspace, io.Discard, nil); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	if recordedGreen(workspace+"/"+greenScanRecord) == "" {
		t.Error("no green record after a green scan")
	}
}

func TestWriteGreenRecord_LeavesNoRecordWhenTheWriteOrRenameFails(t *testing.T) {
	t.Parallel()
	missing := t.TempDir() + "/absent/record.txt"
	writeGreenRecord(missing, "k")
	if got := recordedGreen(missing); got != "" {
		t.Errorf("record after failed write = %q", got)
	}
	dir := t.TempDir()
	target := dir + "/record.txt"
	if err := os.MkdirAll(target+"/keep", 0o755); err != nil {
		t.Fatal(err)
	}
	writeGreenRecord(target, "k")
	if _, err := os.Stat(target + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("tmp file left behind after failed rename: %v", err)
	}
}
