package main

import (
	"errors"
	"io"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

func anyChangeBinder(ev integration.Evidence) (integration.AuditBinding, error) {
	return integration.ClassBinding(ev, integration.RatchetListsClass, func([]string) bool { return true })
}

type unitOfLocalHub struct {
	j    *localJourney
	unit string
}

func newUnitOfLocalHub(t *testing.T, unitPolicy string) unitOfLocalHub {
	t.Helper()
	j := newLocalJourney(t, localPolicy)
	j.branch(t, "cl/unit", "docs: a unit", "unit.md", "unit\n")
	unit := filepath.Join(t.TempDir(), "unit")
	j.work.Git("worktree", "add", "-q", "-b", "cl/other", unit, "main")
	writeShipPolicy(t, unit, unitPolicy)
	j.env.Root = unit
	return unitOfLocalHub{j: j, unit: unit}
}

func TestEveryMainSourceReaderRunFromAUnitWorktreeTakesTheLocalSourceOfTheHub(t *testing.T) {
	t.Parallel()
	for unitName, unitPolicy := range map[string]string{"a github policy": githubPolicy, "a policy without the key": `{}`, "no policy": ""} {
		readers := map[string]func(t *testing.T, h unitOfLocalHub) bool{
			"ship": func(_ *testing.T, h unitOfLocalHub) bool {
				source, rc := resolveShipMainSource(h.unit, io.Discard)
				return rc == 0 && source == "local"
			},
			"batch": func(_ *testing.T, h unitOfLocalHub) bool {
				rc, _, _ := h.j.run("batch", "--dry-run")
				return len(h.j.ghCalls) == 0 && rc != exitIO
			},
			"record-pr": func(_ *testing.T, h unitOfLocalHub) bool {
				h.j.pr(t, 1, "docs: a pr", "pr.md", "pr\n")
				rc, _, _ := h.j.run("record-pr", "--pr", "1", "--class", "docs-review")
				return rc == 0 && len(h.j.ghCalls) == 0
			},
			"record --branch": func(_ *testing.T, h unitOfLocalHub) bool {
				rc, _, _ := h.j.run("record", "--branch", "cl/unit", "--class", "docs-review")
				return rc == 0
			},
			"ratchet record": func(_ *testing.T, h unitOfLocalHub) bool {
				h.j.pr(t, 1, "docs: a pr", "pr.md", "pr\n")
				path, err := recordRatchetPR(ratchetRecordRequest{root: h.unit, pr: 1, bind: anyChangeBinder, env: h.j.env, warn: io.Discard})
				return err == nil && path != "" && len(h.j.ghCalls) == 0
			},
			"loop poll": func(_ *testing.T, h unitOfLocalHub) bool {
				return newLoopMainCIPoll(h.unit) == nil
			},
			"wave next": func(_ *testing.T, h unitOfLocalHub) bool {
				var refusal *waveRefusal
				err := checkWaveMainSource(waveEnv{mainCI: func(string) wavehealth.CIState { return noRecordCI }}, wavePlaneDirs{root: h.unit}, nil)
				return errors.As(err, &refusal) && refusal.code == waveRefusedLocalSource
			},
		}
		for name, takesLocal := range readers {
			t.Run(unitName+" "+name, func(t *testing.T) {
				t.Parallel()
				h := newUnitOfLocalHub(t, unitPolicy)

				if !takesLocal(t, h) {
					t.Fatalf("%s run from a unit worktree with %s did not take the local source of the hub; gh calls %v", name, unitName, h.j.ghCalls)
				}
			})
		}
	}
}
