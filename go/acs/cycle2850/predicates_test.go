//go:build acs

package cycle2850

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	cycleUnderTest  = 9
	codeWindowGrant = "SHIP_WINDOW_ACQUIRED"
	codeLandStart   = "SHIP_LAND_STARTED"
	codeScanTally   = "SHIP_SCAN_SHADOW_TALLY"
	codeScanReused  = "SHIP_SCAN_REUSED"
)

type recoveryLane struct {
	t         *testing.T
	repo      *gittest.Repo
	workspace string
	evolveDir string
	center    *signalcenter.Center
	scans     int
	scanErrs  []error
	gate      ship.RepoContractFunc
}

func newRecoveryLane(t *testing.T) *recoveryLane {
	t.Helper()
	repo := gittest.Fixture(t)
	repo.Write("lane.txt", "the audited change\n")
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "the lane")
	workspace := filepath.Join(t.TempDir(), "runs", "cycle-9")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	center := signalcenter.New()
	center.Subscribe(center.NDJSONSink(func(int) string { return filepath.Join(workspace, "signals.ndjson") }))
	l := &recoveryLane{t: t, repo: repo, workspace: workspace, evolveDir: filepath.Join(t.TempDir(), ".evolve"), center: center}
	l.gate = ship.ReuseScanOnSameTree(l.scan, center)
	return l
}

func (l *recoveryLane) scan(context.Context, string, string, string, string, io.Writer, func([]string)) error {
	l.scans++
	l.center.Emit(signalcenter.Event{
		Cycle: cycleUnderTest, Phase: "ship", Module: signalcenter.ModuleShip, Origin: "scanShadow.tally",
		Kind: signalcenter.KindShipWarning, Severity: signalcenter.SeverityInfo, Code: ship.CodeScanShadowTally,
		Reason: "scan shadow tally (ship)",
	})
	if len(l.scanErrs) == 0 {
		return nil
	}
	err := l.scanErrs[0]
	l.scanErrs = l.scanErrs[1:]
	return err
}

func (l *recoveryLane) run(ctx context.Context) error {
	l.t.Helper()
	return l.gate(ctx, "enforce", l.repo.Dir, "HEAD", l.workspace, io.Discard, nil)
}

func (l *recoveryLane) holdTheWindow() (context.Context, *shipwindow.Lease) {
	l.t.Helper()
	holder := core.ShipWindowSignal{Cycle: cycleUnderTest, RunID: "run-9", Origin: "Orchestrator.holdShipWindow", Holder: shipwindow.HolderRecovery}
	lease, err := shipwindow.Acquire(context.Background(), l.evolveDir, shipwindow.Options{
		OwnerPID:   1,
		OnAcquired: func(a shipwindow.Acquired) { l.center.Emit(holder.Acquired(a)) },
	})
	if err != nil {
		l.t.Fatalf("Acquire: %v", err)
	}
	l.t.Cleanup(func() { _ = lease.Release() })
	return shipwindow.WithHeld(context.Background(), lease), lease
}

func (l *recoveryLane) landStarts() {
	l.center.Emit(signalcenter.Event{
		Cycle: cycleUnderTest, Phase: "ship", Module: signalcenter.ModuleShip, Origin: "land",
		Kind: signalcenter.KindShipWarning, Severity: signalcenter.SeverityInfo, Code: signalcenter.Code(codeLandStart),
		Reason: "the land step of the ship started",
	})
}

type signalLine struct {
	Code   string            `json:"code"`
	Fields map[string]string `json:"fields"`
}

func (l *recoveryLane) signals() []signalLine {
	l.t.Helper()
	l.center.Flush()
	f, err := os.Open(filepath.Join(l.workspace, "signals.ndjson"))
	if err != nil {
		l.t.Fatalf("no signal file written: %v", err)
	}
	defer f.Close()
	var out []signalLine
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var line signalLine
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			l.t.Fatal(err)
		}
		out = append(out, line)
	}
	return out
}

func within(lines []signalLine, from, to string) []signalLine {
	var out []signalLine
	open := false
	for _, line := range lines {
		switch {
		case line.Code == from:
			open = true
		case line.Code == to:
			open = false
		case open:
			out = append(out, line)
		}
	}
	return out
}

func count(lines []signalLine, code string) int {
	n := 0
	for _, line := range lines {
		if line.Code == code {
			n++
		}
	}
	return n
}

func TestC2850_001_ARecoveryShipOnAnIdenticalTreeReusesTheEarlierScanInsideTheWindow(t *testing.T) {
	l := newRecoveryLane(t)
	if err := l.run(context.Background()); err != nil {
		t.Fatalf("the first ship scan: %v", err)
	}
	heldCtx, _ := l.holdTheWindow()

	if err := l.run(heldCtx); err != nil {
		t.Fatalf("the recovery ship scan: %v", err)
	}
	l.landStarts()

	if l.scans != 1 {
		t.Errorf("RED: the scan ran %d times, want 1: the recovery ship on an identical tree must reuse the earlier result", l.scans)
	}
	inWindow := within(l.signals(), codeWindowGrant, codeLandStart)
	if n := count(inWindow, codeScanTally); n != 0 {
		t.Errorf("RED: %d %s signal(s) between %s and %s, want none", n, codeScanTally, codeWindowGrant, codeLandStart)
	}
	if n := count(inWindow, codeScanReused); n != 1 {
		t.Fatalf("RED: %d %s signal(s) inside the window, want 1 so wave latency can count the reuse", n, codeScanReused)
	}
	for _, line := range inWindow {
		if line.Code == codeScanReused && line.Fields["tree"] == "" {
			t.Errorf("RED: %s carries no fields.tree", codeScanReused)
		}
	}
}

func TestC2850_002_AChangedTreeIsNeverReusedAndRunsItsOwnScan(t *testing.T) {
	l := newRecoveryLane(t)
	if err := l.run(context.Background()); err != nil {
		t.Fatalf("the first ship scan: %v", err)
	}
	l.repo.Write("peer.txt", "main moved and the rebase changed the tree\n")
	heldCtx, _ := l.holdTheWindow()

	if err := l.run(heldCtx); err != nil {
		t.Fatalf("the recovery ship scan: %v", err)
	}

	if l.scans != 2 {
		t.Errorf("RED: the scan ran %d times, want 2: a changed tree has no earlier result to reuse", l.scans)
	}
	if n := count(l.signals(), codeScanReused); n != 0 {
		t.Errorf("RED: %d %s signal(s) for a changed tree, want none", n, codeScanReused)
	}
}

func TestC2850_003_ARedScanIsNeverRecordedForReuse(t *testing.T) {
	l := newRecoveryLane(t)
	red := errors.New("the scan went red")
	l.scanErrs = []error{red}
	if err := l.run(context.Background()); !errors.Is(err, red) {
		t.Fatalf("the first ship scan returned %v, want the red it ran into", err)
	}
	heldCtx, _ := l.holdTheWindow()

	if err := l.run(heldCtx); err != nil {
		t.Fatalf("the recovery ship scan: %v", err)
	}

	if l.scans != 2 {
		t.Errorf("RED: the scan ran %d times, want 2: a red scan proves nothing about the tree", l.scans)
	}
	if n := count(l.signals(), codeScanReused); n != 0 {
		t.Errorf("RED: %d %s signal(s) after a red scan, want none", n, codeScanReused)
	}
}

func TestC2850_004_AShipThatHoldsNoWindowScansEveryTime(t *testing.T) {
	l := newRecoveryLane(t)
	for i := 0; i < 2; i++ {
		if err := l.run(context.Background()); err != nil {
			t.Fatalf("ship scan %d: %v", i+1, err)
		}
	}

	if l.scans != 2 {
		t.Errorf("RED: the scan ran %d times, want 2: only a recovery ship under a held window reuses", l.scans)
	}
	if n := count(l.signals(), codeScanReused); n != 0 {
		t.Errorf("RED: %d %s signal(s) without a held window, want none", n, codeScanReused)
	}
}

func TestC2850_005_AReusedScanKeepsEachRunsRecordApart(t *testing.T) {
	first := newRecoveryLane(t)
	if err := first.run(context.Background()); err != nil {
		t.Fatalf("the first ship scan: %v", err)
	}
	other := newRecoveryLane(t)
	heldCtx, _ := other.holdTheWindow()

	if err := other.run(heldCtx); err != nil {
		t.Fatalf("the other run's scan: %v", err)
	}

	if other.scans != 1 {
		t.Errorf("RED: a run with no earlier scan ran %d scans, want 1: a record of another run's workspace must not reach it", other.scans)
	}
}

// acs-predicate: config-check
func TestC2850_006_TheCycleShipPhaseIsBuiltWithTheScanReuse(t *testing.T) {
	path := filepath.Join(acsassert.GoModuleDir(t), "cmd", "evolve", "cmd_cycle.go")
	parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var literals, wired int
	ast.Inspect(parsed, func(n ast.Node) bool {
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		litType, ok := lit.Type.(*ast.SelectorExpr)
		if !ok || litType.Sel.Name != "Config" {
			return true
		}
		if pkg, ok := litType.X.(*ast.Ident); !ok || pkg.Name != "ship" {
			return true
		}
		literals++
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			if key, ok := kv.Key.(*ast.Ident); !ok || key.Name != "RepoContract" {
				continue
			}
			call, ok := kv.Value.(*ast.CallExpr)
			if !ok {
				continue
			}
			fun, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || fun.Sel.Name != "ReuseScanOnSameTree" {
				continue
			}
			if pkg, ok := fun.X.(*ast.Ident); ok && pkg.Name == "ship" {
				wired++
			}
		}
		return true
	})
	if literals == 0 {
		t.Fatalf("no ship.Config literal in %s: the probe finds nothing", path)
	}
	if wired != literals {
		t.Errorf("RED: %d of %d ship.Config literal(s) in cmd_cycle.go set RepoContract to ship.ReuseScanOnSameTree(...): a ship phase built without it scans again inside a recovery window", wired, literals)
	}
}
