package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type amplifyRow struct {
	cycle                 int
	phase, cli            string
	profile, purpose      string
	input, output, cr, cw int
	status                string
}

func writeAmplifyLedger(t *testing.T, root string, rows []amplifyRow) {
	t.Helper()
	perCycle := map[int][]string{}
	for i, r := range rows {
		status := r.status
		if status == "" {
			status = "measured"
		}
		rec := map[string]any{
			"schema_version": 2, "call_id": fmt.Sprintf("a%d-%d", r.cycle, i), "ts": "2026-11-01T00:00:00Z",
			"agent": r.phase, "phase": r.phase, "cli": r.cli, "model": "balanced", "attempt": 1, "cycle": r.cycle,
			"tokens": map[string]int{"input": r.input, "output": r.output, "cache_read": r.cr, "cache_write": r.cw},
			"source": "transcript", "usage_status": status, "tripwire": false, "fill_pct": 0,
		}
		if r.profile != "" {
			rec["profile"] = r.profile
		}
		if r.purpose != "" {
			rec["purpose"] = r.purpose
		}
		line, err := json.Marshal(rec)
		if err != nil {
			t.Fatal(err)
		}
		perCycle[r.cycle] = append(perCycle[r.cycle], string(line))
	}
	for cycle, lines := range perCycle {
		ws := filepath.Join(root, ".evolve", "runs", fmt.Sprintf("cycle-%d", cycle))
		if err := os.MkdirAll(ws, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, "llm-calls.ndjson"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

type amplifyReport struct {
	Rows            int      `json:"rows"`
	UnmeasuredRows  int      `json:"unmeasured_rows"`
	UnmeasuredShare float64  `json:"unmeasured_share"`
	CWU             float64  `json:"cwu_millions"`
	M2              *float64 `json:"m2_cwu_per_shipped"`
	Totals          struct {
		Input      int `json:"input"`
		Output     int `json:"output"`
		CacheRead  int `json:"cache_read"`
		CacheWrite int `json:"cache_write"`
	} `json:"totals"`
	Groups []struct {
		Key    map[string]string `json:"key"`
		Rows   int               `json:"rows"`
		Tokens struct {
			Input      int `json:"input"`
			Output     int `json:"output"`
			CacheRead  int `json:"cache_read"`
			CacheWrite int `json:"cache_write"`
		} `json:"tokens"`
	} `json:"groups"`
}

func amplifyJSON(t *testing.T, root string, args ...string) amplifyReport {
	t.Helper()
	var out, errb bytes.Buffer
	full := append([]string{"--project-root", root, "--source", "llm-calls", "--json"}, args...)
	if code := runTokensReport(full, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	var rep amplifyReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	return rep
}

func TestTokensAmplify_ZeroTokenRowsGiveZeroCWUAndKeepRowCount(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeAmplifyLedger(t, root, []amplifyRow{{cycle: 5, phase: "build", cli: "claude-tmux"}, {cycle: 5, phase: "scout", cli: "claude-tmux"}})
	rep := amplifyJSON(t, root, "--cycles", "5-5")
	if rep.Rows != 2 || rep.CWU != 0 || rep.UnmeasuredRows != 0 || rep.UnmeasuredShare != 0 {
		t.Fatalf("rows=%d cwu=%v unmeasured=%d share=%v", rep.Rows, rep.CWU, rep.UnmeasuredRows, rep.UnmeasuredShare)
	}
}

func TestTokensAmplify_AllRowsUnmeasuredGivesShareOne(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeAmplifyLedger(t, root, []amplifyRow{
		{cycle: 9, phase: "build", cli: "claude-tmux", status: "unavailable"},
		{cycle: 9, phase: "audit", cli: "claude-tmux", status: "unavailable"},
	})
	rep := amplifyJSON(t, root, "--cycles", "9-9")
	if rep.UnmeasuredRows != 2 || math.Abs(rep.UnmeasuredShare-1) > 1e-9 {
		t.Fatalf("unmeasured=%d share=%v", rep.UnmeasuredRows, rep.UnmeasuredShare)
	}
}

func TestTokensAmplify_LargeCountsDoNotOverflowTheSums(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const big = 3_000_000_000
	writeAmplifyLedger(t, root, []amplifyRow{
		{cycle: 11, phase: "build", cli: "claude-tmux", cr: big},
		{cycle: 11, phase: "scout", cli: "claude-tmux", cr: big},
	})
	rep := amplifyJSON(t, root, "--cycles", "11-11")
	if rep.Totals.CacheRead != 2*big {
		t.Fatalf("cache_read = %d, want %d", rep.Totals.CacheRead, 2*big)
	}
	if math.Abs(rep.CWU-600) > 1e-6 {
		t.Fatalf("cwu = %v, want 600", rep.CWU)
	}
}

func TestTokensAmplify_SingleCycleRangeExcludesNeighbours(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeAmplifyLedger(t, root, []amplifyRow{
		{cycle: 20, phase: "build", cli: "claude-tmux", input: 1_000_000},
		{cycle: 21, phase: "build", cli: "claude-tmux", input: 2_000_000},
		{cycle: 22, phase: "build", cli: "claude-tmux", input: 4_000_000},
	})
	rep := amplifyJSON(t, root, "--cycles", "21-21")
	if rep.Totals.Input != 2_000_000 || rep.Rows != 1 {
		t.Fatalf("input=%d rows=%d", rep.Totals.Input, rep.Rows)
	}
}

func TestTokensAmplify_GroupsByTwoDimensionsSumToTotalsWithUnsetKey(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeAmplifyLedger(t, root, []amplifyRow{
		{cycle: 30, phase: "build", cli: "claude-tmux", profile: "build", input: 1_000_000, cr: 5},
		{cycle: 30, phase: "build", cli: "claude-tmux", input: 2_000_000, cr: 7},
		{cycle: 30, phase: "scout", cli: "claude-tmux", profile: "scout", output: 3_000_000, cw: 11},
	})
	rep := amplifyJSON(t, root, "--cycles", "30-30", "--by", "phase,profile")
	var in, out, cr, cw, rows int
	sawUnset := false
	for _, g := range rep.Groups {
		in += g.Tokens.Input
		out += g.Tokens.Output
		cr += g.Tokens.CacheRead
		cw += g.Tokens.CacheWrite
		rows += g.Rows
		if g.Key["profile"] == "(unset)" {
			sawUnset = true
		}
	}
	if in != rep.Totals.Input || out != rep.Totals.Output || cr != rep.Totals.CacheRead || cw != rep.Totals.CacheWrite || rows != rep.Rows {
		t.Fatalf("groups %d/%d/%d/%d rows %d differ from totals %+v rows %d", in, out, cr, cw, rows, rep.Totals, rep.Rows)
	}
	if !sawUnset || len(rep.Groups) != 3 {
		t.Fatalf("groups = %+v, want 3 with an (unset) profile", rep.Groups)
	}
}

func TestTokensAmplify_MalformedLineCountsAsUnmeasuredAndOthersStillSum(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeAmplifyLedger(t, root, []amplifyRow{{cycle: 40, phase: "build", cli: "claude-tmux", input: 1_000_000}})
	path := filepath.Join(root, ".evolve", "runs", "cycle-40", "llm-calls.ndjson")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("{not json\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	rep := amplifyJSON(t, root, "--cycles", "40-40")
	if rep.Totals.Input != 1_000_000 || rep.UnmeasuredRows < 1 {
		t.Fatalf("input=%d unmeasured=%d", rep.Totals.Input, rep.UnmeasuredRows)
	}
}

func TestTokensAmplify_ReversedCycleRangeIsRefused(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var out, errb bytes.Buffer
	code := runTokensReport([]string{"--project-root", root, "--source", "llm-calls", "--cycles", "9-3"}, &out, &errb)
	if code == 0 {
		t.Fatalf("reversed range accepted: %s", out.String())
	}
}

func TestTokensAmplify_NegativeWeightInPolicyIsRefused(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeAmplifyLedger(t, root, []amplifyRow{{cycle: 50, phase: "build", cli: "claude-tmux", input: 1}})
	policy := `{"telemetry":{"token_weights":{"claude":{"cache_read":-1}}}}`
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := runTokensReport([]string{"--project-root", root, "--source", "llm-calls", "--cycles", "50-50"}, &out, &errb); code == 0 {
		t.Fatalf("negative weight accepted: %s", out.String())
	}
}

func TestTokensAmplify_PartialPolicyOverrideKeepsOtherDefaults(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeAmplifyLedger(t, root, []amplifyRow{{cycle: 60, phase: "build", cli: "claude-tmux", input: 1_000_000, output: 1_000_000}})
	policy := `{"telemetry":{"token_weights":{"claude":{"cache_read":0}}}}`
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := amplifyJSON(t, root, "--cycles", "60-60")
	if math.Abs(rep.CWU-6.0) > 1e-6 {
		t.Fatalf("cwu = %v, want 6.0 (input 1 + output 1 x 5)", rep.CWU)
	}
}
