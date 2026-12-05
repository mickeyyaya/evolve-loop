package lanetime

import (
	"fmt"
	"testing"
)

func verifyLineOf(second int, site, outcome string, ms int) string {
	return sig(0, second, 11, "loop.warning", "", CodeComposedVerify, map[string]string{"site": site, "ms": fmt.Sprint(ms), "outcome": outcome})
}

func rusageLineOf(second int, source, step, usage string, wallMS int, user, sys, peak string) string {
	return sig(0, second, 11, "loop.warning", "", CodeTestRusage, map[string]string{
		"source": source, "step": step, "usage": usage, "wall_ms": fmt.Sprint(wallMS), "user_s": user, "sys_s": sys, "peak_rss_mb": peak,
	})
}

func tallyLineOf(second int, gate string, packages, tags, hand, impure, unknown int) string {
	return sig(0, second, 11, "ship.warning", "", CodeScanTally, map[string]string{
		"gate": gate, "packages": fmt.Sprint(packages), "uncacheable": fmt.Sprint(tags + hand + impure + unknown),
		"uncacheable_tags": fmt.Sprint(tags), "uncacheable_hand_listed": fmt.Sprint(hand),
		"uncacheable_impure": fmt.Sprint(impure), "uncacheable_unknown": fmt.Sprint(unknown),
	})
}

func baseOf(t *testing.T, cycles map[int][]string) Base {
	t.Helper()
	base, err := BaseOf(writeRunDirs(t, cycles), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return base
}

func TestBaseT0_PIntCountsOnlyGreenAndRedVerifiesAndKeepsSitesApart(t *testing.T) {
	t.Parallel()
	cv := baseOf(t, map[int][]string{
		1: {verifyLineOf(1, "identity", "green", 10000), verifyLineOf(2, "identity", "red", 20000), verifyLineOf(3, "scoped", "infra", 30000)},
		2: {verifyLineOf(1, "scoped", "green", 40000), "not json"},
	}).ComposedVerify
	if cv.NT != 4 || cv.NPInt != 3 || cv.PInt == nil || *cv.PInt != 1.0/3.0 {
		t.Fatalf("n_t %d n_pint %d p_int %v, want 4, 3 and 1/3", cv.NT, cv.NPInt, cv.PInt)
	}
	if cv.TP50S == nil || *cv.TP50S != 20 || cv.TP90S == nil || *cv.TP90S != 40 {
		t.Errorf("t_p50 %v t_p90 %v, want 20 and 40", cv.TP50S, cv.TP90S)
	}
	var identity SiteTime = cv.BySite["identity"]
	if got := identity; got.N != 2 || *got.TP50S != 10 {
		t.Errorf("identity site %+v, want n 2 and p50 10", got)
	}
	if got := cv.BySite["scoped"]; got.N != 2 || *got.TP90S != 40 {
		t.Errorf("scoped site %+v, want n 2 and p90 40", got)
	}
}

func TestBaseT0_NoVerifyGivesNullRatesNotZero(t *testing.T) {
	t.Parallel()
	cv := baseOf(t, map[int][]string{1: {sig(0, 1, 11, "phase.dispatched", "scout", "", nil)}}).ComposedVerify
	if cv.NT != 0 || cv.PInt != nil || cv.TP50S != nil || cv.TP90S != nil || len(cv.BySite) != 0 {
		t.Fatalf("composed verify %+v, want zero counts and null rates", cv)
	}
}

func TestBaseT0_FloorSumsCPUAndKeepsScanAndUnavailableApart(t *testing.T) {
	t.Parallel()
	b := baseOf(t, map[int][]string{1: {
		rusageLineOf(1, "build-floor", "cover", "measured", 10000, "2", "0.5", "300.5"),
		rusageLineOf(2, "build-floor", "cover", "measured", 5000, "1", "0.5", "100"),
		rusageLineOf(3, "build-floor", "pack", "unavailable", 4000, "", "", ""),
		rusageLineOf(4, "ship-scan", "pack", "measured", 60000, "100", "20", "900"),
		rusageLineOf(5, "other", "pack", "measured", 1000, "9", "9", "9"),
	}})
	if b.Floor.N != 2 || b.Floor.Unavailable != 1 || *b.Floor.CPUTotalS != 4 || *b.Floor.PeakRSSMaxMB != 300.5 {
		t.Fatalf("floor %+v, want n 2, unavailable 1, cpu 4 and peak 300.5", b.Floor)
	}
	var floor CPUMeasure = b.Floor
	var cover StepCPU = floor.ByStep["cover"]
	if got := cover; got.N != 2 || got.CPUS != 4 || got.WallS != 15 {
		t.Errorf("cover step %+v, want n 2, cpu 4 and wall 15", got)
	}
	if *b.Scan.CPUTotalS != 120 || *b.Scan.PeakRSSMaxMB != 900 {
		t.Errorf("scan %+v, want cpu 120 and peak 900", b.Scan)
	}
}

func TestBaseT0_EmptyFloorGivesNullCPU(t *testing.T) {
	t.Parallel()
	b := baseOf(t, map[int][]string{1: {sig(0, 1, 11, "phase.dispatched", "scout", "", nil)}})
	if b.Floor.CPUTotalS != nil || b.Floor.PeakRSSMaxMB != nil || b.Scan.CPUTotalS != nil {
		t.Fatalf("floor %+v scan %+v, want null CPU and RSS", b.Floor, b.Scan)
	}
}

func TestBaseT0_CacheSumsTheMissReasonsOfEachGate(t *testing.T) {
	t.Parallel()
	var cache CacheMeasure = baseOf(t, map[int][]string{
		1: {tallyLineOf(1, "build-floor", 5, 2, 1, 1, 1), tallyLineOf(2, "ship", 80, 4, 3, 60, 1)},
		2: {tallyLineOf(1, "build-floor", 3, 0, 0, 3, 0)},
	}).Cache
	by := cache.ByGate
	if want := (GateCache{Packages: 8, Uncacheable: 8, Tags: 2, HandListed: 1, Impure: 4, Unknown: 1}); by["build-floor"] != want {
		t.Errorf("build-floor %+v, want %+v", by["build-floor"], want)
	}
	if want := (GateCache{Packages: 80, Uncacheable: 68, Tags: 4, HandListed: 3, Impure: 60, Unknown: 1}); by["ship"] != want {
		t.Errorf("ship %+v, want %+v", by["ship"], want)
	}
}
