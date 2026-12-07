package main

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfheal"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const codeStopKeysRetired signalcenter.Code = "GATE_REPO_MAIN_RED_STOP_KEYS_RETIRED"

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleGateRepo, codeStopKeysRetired, "a stop holds origin CI keys at a local main source, where no origin CI exists to turn them green, so the batch retired them instead of holding on them; fields.keys (package.Test of each retired key), main, fix_item, remaining (package.Test of the keys that still hold, empty when the stop ended)")
}

func retireOriginKeys(release selfheal.StopRelease, warn io.Writer, by string) error {
	before, holds := selfheal.ReadStop(release.EvolveDir, warn)
	if !holds {
		return nil
	}
	retired := slices.DeleteFunc(slices.Clone(before.Keys), func(k baseattr.Key) bool { return !core.IsCIKey(k) })
	if len(retired) == 0 {
		return nil
	}
	if err := release.Keys(retired, by); err != nil {
		return err
	}
	remaining := ""
	if after, stillHolds := selfheal.ReadStop(release.EvolveDir, io.Discard); stillHolds {
		remaining = baseattr.Names(after.Keys)
	}
	e := release.Event
	e.Module, e.Kind, e.Code = signalcenter.ModuleGateRepo, signalcenter.KindGateCorrected, codeStopKeysRetired
	e.Severity = signalcenter.SeverityInfo
	e.Reason = "main-red stop: " + baseattr.Names(retired) + " retired, because no check at a local main source can turn it green"
	e.Fields = map[string]string{"keys": baseattr.Names(retired), "main": before.MainSHA, "fix_item": before.FixItem, "remaining": remaining}
	release.Emit(e)
	return nil
}

func (w stopWiring) retireOriginKeysAtLocal() {
	if !w.sourceIsLocal() {
		return
	}
	if err := retireOriginKeys(w.release(), w.warn, "retired at a local main source"); err != nil {
		fmt.Fprintf(w.warn, "[integration] WARN main-red stop retire: %v\n", err)
	}
}

type retiringHold struct {
	*selfheal.StopHold
	wiring stopWiring
}

func (h retiringHold) Red(landing string) error {
	h.wiring.retireOriginKeysAtLocal()
	return h.StopHold.Red(landing)
}

func (h retiringHold) Admit(ctx context.Context, main, tip string) ([]baseattr.Key, error) {
	h.wiring.retireOriginKeysAtLocal()
	return h.StopHold.Admit(ctx, main, tip)
}
