package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciwatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
)

func TestWireOrchestrator_ShipMainCIReadsTheVerdictRecordAtLocal(t *testing.T) {
	j, _ := stepJourney(t, "cover-changed", testFailOutput)
	head := j.mainHead()
	if rc, out, errb := j.run("verify"); rc != exitRefused {
		t.Fatalf("verify rc=%d out=%q err=%q", rc, out, errb)
	}
	d := wiredWithRealPhasesAt(t, j.work.Dir)
	ship, ok := d.Runners[core.PhaseShip].(interface{ MainCIFetcher() ciwatch.Fetcher })
	if !ok {
		t.Fatalf("ship runner %T exposes no MainCIFetcher accessor", d.Runners[core.PhaseShip])
	}

	run, err := ship.MainCIFetcher()(context.Background(), head)

	recordPath := filepath.Join(j.evolveDir(), localCIDir, head+".json")
	if err != nil || run.Conclusion != "failure" || run.HeadSHA != head || !isRecordFile(t, run.RunURL, recordPath) {
		t.Fatalf("run = %+v, err %v; the wired ship CI source must read the verdict record %s", run, err, recordPath)
	}
}

func TestWireOrchestrator_ShipMainCIWired(t *testing.T) {
	d := wiredWithRealPhases(t)
	w, ok := d.Runners[core.PhaseShip].(interface{ MainCIWired() bool })
	if !ok {
		t.Fatalf("ship runner %T exposes no MainCIWired accessor", d.Runners[core.PhaseShip])
	}
	if !w.MainCIWired() {
		t.Fatal("the production root must set ship.Config.MainCI")
	}
}
