package ship

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const (
	CodeScanReused signalcenter.Code = "SHIP_SCAN_REUSED"

	greenScanRecord   = "ship-scan-green-tree.txt"
	reuseTreeMaxBytes = int64(1) << 32
)

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleShip, CodeScanReused, "a recovery ship under a held ship window reused the earlier green scan because the lane tree is identical; fields.tree is the tree id and no scan ran inside the window")
}

func ReuseScanOnSameTree(scan RepoContractFunc, signals *signalcenter.Center) RepoContractFunc {
	if scan == nil {
		scan = runRepoContractGateAt
	}
	return func(ctx context.Context, gate, root, baseRef, workspace string, stderr io.Writer, cleared func([]string)) error {
		tree, terr := treeID(ctx, sysexec.DefaultRunner, root, reuseTreeMaxBytes)
		record := filepath.Join(workspace, greenScanRecord)
		key := gate + "\n" + baseRef + "\n" + tree + "\n"
		if terr == nil && shipwindow.Held(ctx) && recordedGreen(record) == key {
			emitScanReused(signals, workspace, tree)
			return nil
		}
		err := scan(ctx, gate, root, baseRef, workspace, stderr, cleared)
		switch {
		case err != nil || terr != nil:
			_ = os.Remove(record)
		default:
			writeGreenRecord(record, key)
		}
		return err
	}
}

func recordedGreen(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}

func writeGreenRecord(path, key string) {
	tmp := path + ".tmp"
	if os.WriteFile(tmp, []byte(key), 0o644) != nil {
		return
	}
	if os.Rename(tmp, path) != nil {
		_ = os.Remove(tmp)
	}
}

func emitScanReused(signals *signalcenter.Center, workspace, tree string) {
	if signals == nil {
		return
	}
	cycle, _ := strconv.Atoi(strings.TrimPrefix(filepath.Base(workspace), "cycle-"))
	signals.Emit(signalcenter.Event{
		Cycle: cycle, Phase: "ship", Module: signalcenter.ModuleShip, Origin: "ReuseScanOnSameTree",
		Kind: signalcenter.KindShipWarning, Severity: signalcenter.SeverityInfo, Code: CodeScanReused,
		Reason: "recovery ship reused the earlier green scan on an identical tree",
		Fields: map[string]string{"tree": tree},
	})
}
