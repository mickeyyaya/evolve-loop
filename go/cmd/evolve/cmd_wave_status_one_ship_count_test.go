package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"testing"
)

var (
	outcomeShipCount = regexp.MustCompile(`(?m)^outcome: (\d+) of (\d+) cycles shipped$`)
	costShipCount    = regexp.MustCompile(`(?m)^cost: .*\((\d+) of (\d+) shipped\)`)
	costNoShipCount  = regexp.MustCompile(`(?m)^cost: +not defined \((\d+) of (\d+) cycle`)
)

func shipCountOf(t *testing.T, re *regexp.Regexp, text string) string {
	t.Helper()
	m := re.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	shipped, _ := strconv.Atoi(m[1])
	cycles, _ := strconv.Atoi(m[2])
	return fmt.Sprintf("%d of %d", shipped, cycles)
}

func TestWaveStatus_OneShipCount(t *testing.T) {
	t.Parallel()
	p, _ := rwResumedShipPlane(t)
	h := newWaveHarness()

	rc := h.run("status", "--project-root", p.root)

	text := h.stdout.String()
	outcome := shipCountOf(t, outcomeShipCount, text)
	cost := shipCountOf(t, costShipCount, text)
	if cost == "" {
		cost = shipCountOf(t, costNoShipCount, text)
	}
	if rc != 0 || outcome != "1 of 2" {
		t.Fatalf("rc = %d, outcome line count %q, want 1 of 2:\n%s", rc, outcome, text)
	}
	if cost != outcome {
		t.Errorf("cost line counts %q, outcome line counts %q, want one count on each line:\n%s", cost, outcome, text)
	}
}

func TestWaveStatus_OneShipCountInTheJSONReport(t *testing.T) {
	t.Parallel()
	p, _ := rwResumedShipPlane(t)
	h := newWaveHarness()

	rc := h.run("status", "--json", "--project-root", p.root)

	var got waveStatusReport
	if err := json.Unmarshal(h.stdout.Bytes(), &got); err != nil || rc != 0 {
		t.Fatalf("rc = %d, decode %v:\n%s", rc, err, h.stdout.String())
	}
	cost := got.Measures.Cost
	if got.Outcome != "1 of 2 cycles shipped" {
		t.Fatalf("outcome %q, want 1 of 2 cycles shipped", got.Outcome)
	}
	if cost.Shipped != 1 || cost.Started != 2 {
		t.Errorf("cost counts %d of %d, want 1 of 2, the count of the outcome line", cost.Shipped, cost.Started)
	}
	if last := got.Runs[len(got.Runs)-1].Measures.Cost; !reflect.DeepEqual(last, cost) {
		t.Errorf("newest run cost %+v differs from the report cost %+v", last, cost)
	}
	if got.Measures.Landed != cost.Shipped {
		t.Errorf("measures landed %d, cost shipped %d, want one count", got.Measures.Landed, cost.Shipped)
	}
}

func TestWaveStatus_AWaveWithNoResumedCycleKeepsItsCount(t *testing.T) {
	t.Parallel()
	p := newWavePlane(t)
	p.seedMeasuredRuns()
	h := newWaveHarness()

	rc := h.run("status", "--json", "--project-root", p.root)

	var got waveStatusReport
	if err := json.Unmarshal(h.stdout.Bytes(), &got); err != nil || rc != 0 {
		t.Fatalf("rc = %d, decode %v:\n%s", rc, err, h.stdout.String())
	}
	if got.Outcome != "2 of 2 cycles shipped" || got.Measures.Cost.Shipped != 2 || got.Measures.Cost.Started != 2 {
		t.Errorf("outcome %q, cost %d of %d, want 2 of 2 on both", got.Outcome, got.Measures.Cost.Shipped, got.Measures.Cost.Started)
	}
}
