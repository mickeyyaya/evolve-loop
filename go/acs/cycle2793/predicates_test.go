//go:build acs

package cycle2793

import (
	"encoding/json"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const deadlineBasisRun = "^TestNewLaneLeases_(TheLogPrintsTheDeadlineOfBothBases|TheDeadlineBasisChoosesTheLeaseDeadline|AShippedBasisWithNoShippedLaneTakesTheFloor)$"

const deadlineBasisTestCount = 3

const perTestBudgetSeconds = 1.0

type testEvent struct {
	Action  string  `json:"Action"`
	Test    string  `json:"Test"`
	Elapsed float64 `json:"Elapsed"`
}

type deadlineBasisRunResult struct {
	events []testEvent
	output string
	failed bool
}

func startCPUBurners(t *testing.T) {
	t.Helper()
	stop := make(chan struct{})
	var burners sync.WaitGroup
	for i := 0; i < runtime.NumCPU(); i++ {
		burners.Add(1)
		go func() {
			defer burners.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
			}
		}()
	}
	t.Cleanup(func() {
		close(stop)
		burners.Wait()
	})
}

func runDeadlineBasisTestsUnderLoad(t *testing.T, count string) deadlineBasisRunResult {
	t.Helper()
	startCPUBurners(t)
	stdout, stderr, _, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t),
		"go", "test", "-json", "-count="+count, "-cpu=1", "-run", deadlineBasisRun, "./cmd/evolve")
	result := deadlineBasisRunResult{output: stdout + stderr, failed: err != nil}
	for _, line := range strings.Split(stdout, "\n") {
		var ev testEvent
		if json.Unmarshal([]byte(line), &ev) == nil && ev.Action != "" {
			result.events = append(result.events, ev)
		}
	}
	return result
}

func (r deadlineBasisRunResult) countAction(action string) int {
	n := 0
	for _, ev := range r.events {
		if ev.Test != "" && ev.Action == action {
			n++
		}
	}
	return n
}

func (r deadlineBasisRunResult) slowestPass() (string, float64) {
	name, slowest := "", 0.0
	for _, ev := range r.events {
		if ev.Test != "" && ev.Action == "pass" && ev.Elapsed >= slowest {
			name, slowest = ev.Test, ev.Elapsed
		}
	}
	return name, slowest
}

func TestC2793_001_DeadlineBasisTestsFinishUnderOneSecondAtOneProcUnderLoad(t *testing.T) {
	r := runDeadlineBasisTestsUnderLoad(t, "1")
	if r.failed {
		t.Fatalf("go test failed under load:\n%s", acsassert.OutputTail(r.output, 40))
	}
	if got := r.countAction("pass"); got != deadlineBasisTestCount {
		t.Fatalf("passed tests = %d, want %d (the -run pattern must match all three deadline-basis tests)", got, deadlineBasisTestCount)
	}
	if paused := r.countAction("pause"); paused != 0 {
		t.Errorf("%d deadline-basis test(s) parked on t.Parallel (a pause event); parked tests wait for a package-wide parallel slot, so their wall time is set by host load", paused)
	}
	if name, slowest := r.slowestPass(); slowest >= perTestBudgetSeconds {
		t.Errorf("%s took %.2fs, want under %.0fs", name, slowest, perTestBudgetSeconds)
	}
}

func TestC2793_002_DeadlineBasisTestsPassTwentyRunsUnderLoad(t *testing.T) {
	const runs = 20
	r := runDeadlineBasisTestsUnderLoad(t, "20")
	if r.failed {
		t.Fatalf("go test -count=%d failed under load:\n%s", runs, acsassert.OutputTail(r.output, 40))
	}
	if got, want := r.countAction("pass"), runs*deadlineBasisTestCount; got != want {
		t.Fatalf("passed test runs = %d, want %d", got, want)
	}
	if got := r.countAction("fail"); got != 0 {
		t.Errorf("%d failing test run(s) under load", got)
	}
	if paused := r.countAction("pause"); paused != 0 {
		t.Errorf("%d pause event(s) across %d runs; the tests must not join the parallel pool", paused, runs)
	}
	if name, slowest := r.slowestPass(); slowest >= perTestBudgetSeconds {
		t.Errorf("%s took %.2fs across %d runs, want under %.0fs", name, slowest, runs, perTestBudgetSeconds)
	}
}
