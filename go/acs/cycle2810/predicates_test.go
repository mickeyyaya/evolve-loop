//go:build acs

package cycle2810

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var poolStart = time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)

func fullPool() []lanetime.Sample {
	return []lanetime.Sample{{At: poolStart, Live: 10, Target: 10}}
}

func runNamedTests(t *testing.T, pkg, pattern string) string {
	t.Helper()
	root := acsassert.RepoRoot(t)
	out, errOut, code, err := acsassert.SubprocessOutputIn(filepath.Join(root, "go"),
		"go", "test", "-count=1", "-v", pkg, "-run", pattern)
	if err != nil || code != 0 {
		t.Fatalf("go test %s exit=%d err=%v\n%s\n%s", pkg, code, err, out, errOut)
	}
	return out
}

func TestC2810_001_AnOpenWindowEndsAtNowNotAtTheLastSample(t *testing.T) {
	got := lanetime.SlotUse(fullPool(), time.Time{}, time.Time{}, poolStart.Add(2*time.Hour))
	if got.Window != 2*time.Hour || got.UsedSlotHours != 20 {
		t.Errorf("slots = %+v, want Window 2h and UsedSlotHours 20", got)
	}
}

func TestC2810_002_AnOpenWindowWithNoNowKeepsTheLastSampleAsItsEnd(t *testing.T) {
	samples := append(fullPool(), lanetime.Sample{At: poolStart.Add(time.Hour), Live: 10, Target: 10})
	got := lanetime.SlotUse(samples, time.Time{}, time.Time{}, poolStart.Add(30*time.Minute))
	if got.Window != time.Hour {
		t.Errorf("window = %s, want 1h: a now before the last sample must not shrink it", got.Window)
	}
}

func TestC2810_003_AnEndedWaveKeepsItsWindowEndWhateverNowIs(t *testing.T) {
	got := lanetime.SlotUse(fullPool(), time.Time{}, poolStart.Add(time.Hour), poolStart.Add(9*time.Hour))
	if got.Window != time.Hour || got.UsedSlotHours != 10 {
		t.Errorf("slots = %+v, want Window 1h and UsedSlotHours 10", got)
	}
}

func TestC2810_004_WaveLatencyReportsTheWindowToWallClockFromTheProductionCommand(t *testing.T) {
	out := runNamedTests(t, "./cmd/evolve", `^TestWaveLatency_(AnOpenWaveWindowReachesNowWhenThePoolHasGoneQuiet|AnEndedWaveWindowStopsAtItsEndNotAtNow)$`)
	for _, name := range []string{"AnOpenWaveWindowReachesNowWhenThePoolHasGoneQuiet", "AnEndedWaveWindowStopsAtItsEndNotAtNow"} {
		if !strings.Contains(out, "--- PASS: TestWaveLatency_"+name) {
			t.Errorf("%s did not run and pass:\n%s", name, out)
		}
	}
}
