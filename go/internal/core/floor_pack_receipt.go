package core

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/atomicwrite"
	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

const (
	FloorPackReceiptFile = "floor-pack-receipt.json"
	FloorFastReceiptFile = "floor-fast-guard-receipt.json"
)

var (
	guardGreen    = treeidentity.GuardGreen.String()
	guardRed      = treeidentity.GuardRed.String()
	guardUnjudged = treeidentity.GuardUnjudged.String()
)

const (
	tierFast       = "fast"
	tierPack       = "pack"
	causeDeadline  = "deadline"
	causeError     = "error"
	causeNotRun    = "not_run"
	causeNoKey     = "no_key"
	causeTreeMoved = "tree_moved"
	causeParentEnd = "parent_ended"
	causeWindow    = "window"
)

type floorReceipt struct {
	Tier      string `json:"tier"`
	Tree      string `json:"tree"`
	Outcome   string `json:"outcome"`
	Cause     string `json:"cause,omitempty"`
	Selection string `json:"selection,omitempty"`
	ElapsedMS int64  `json:"elapsed_ms"`
	Tries     int    `json:"tries"`
}

func writeFloorReceipt(workspace, file string, r floorReceipt) error {
	if workspace == "" {
		return nil
	}
	return atomicwrite.JSON(filepath.Join(workspace, file), r)
}

func readFloorReceipt(workspace, file string) (floorReceipt, bool) {
	raw, err := os.ReadFile(filepath.Join(workspace, file))
	if err != nil {
		return floorReceipt{}, false
	}
	var r floorReceipt
	return r, json.Unmarshal(raw, &r) == nil
}

func GuardsGreenOn(workspace string, tree0 TreeKey, selection string) bool {
	if selection == "" {
		return false
	}
	r, ok := readFloorReceipt(workspace, FloorPackReceiptFile)
	if !ok || r.Outcome != guardGreen || r.Cause != "" || r.Selection != selection {
		return false
	}
	judged, err := NewTreeKey(r.Tree)
	return err == nil && tree0.Matches(judged)
}
