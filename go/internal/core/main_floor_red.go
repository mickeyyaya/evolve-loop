package core

import (
	"fmt"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainstop"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	FloorPackage = "local-floor"

	CodeMainFloorRed signalcenter.Code = "GATE_REPO_MAIN_FLOOR_RED"
)

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleGateRepo, CodeMainFloorRed, "a verdict record of the head of the local main is red, and no stop held, so the main-red stop opened with the floor key of the red tier and each package key of the record; ship refuses each landing at enforce until a green record of the head releases the stop; fields.main (the head commit), keys (each key of the record), fix_item, fix_item_error (empty when the item is in the inbox)")
}

func IsFloorKey(k baseattr.Key) bool {
	return k.Package == FloorPackage
}

func FloorRedKeys(rec integration.VerdictRecord) []baseattr.Key {
	keys := make([]baseattr.Key, 0, len(rec.Red)+len(rec.Keys))
	for _, tier := range rec.Red {
		keys = append(keys, baseattr.Key{Package: FloorPackage, Test: tier})
	}
	return append(keys, rec.Keys...)
}

func OpenMainFloorRedStop(projectRoot string, rec integration.VerdictRecord) (bool, error) {
	return mainRedStopOpener{now: time.Now}.open(projectRoot, baseattr.Verdict{MainRed: FloorRedKeys(rec), Main: rec.Commit})
}

func FloorRedIncident(rec integration.VerdictRecord, origin string, fileErr error) signalcenter.Event {
	keys, fixItem := baseattr.Names(FloorRedKeys(rec)), mainstop.FixItemID(rec.Commit)
	e := signalcenter.Event{
		Module: signalcenter.ModuleGateRepo, Origin: origin, Kind: signalcenter.KindLoopWarning,
		Severity: signalcenter.SeverityWarn, Code: CodeMainFloorRed,
		Reason: fmt.Sprintf("the local floor is red at the head %s (%s), so the main-red stop is open; next: build the inbox item %s, or run evolve integration rerun when the red is a flake", rec.Commit, keys, fixItem),
		Fields: map[string]string{"keys": keys, "main": rec.Commit, "fix_item": fixItem, "fix_item_error": errText(fileErr)},
	}
	if fileErr != nil {
		e.Severity = signalcenter.SeverityIncident
		e.Reason += fmt.Sprintf("; the fix item is not in the inbox (%v), and the next red record files it again", fileErr)
	}
	return e
}
