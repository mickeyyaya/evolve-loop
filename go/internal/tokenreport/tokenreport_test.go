package tokenreport

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/llmcalls"
)

func writeCycle(t *testing.T, evolveDir string, id int, shipped bool, recs ...llmcalls.Record) {
	t.Helper()
	ws := filepath.Join(evolveDir, "runs", "cycle-"+strconv.Itoa(id))
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]bool{"shipped": shipped})
	if err := os.WriteFile(filepath.Join(ws, "run.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, r := range recs {
		if err := llmcalls.AppendWorkspace(ws, r); err != nil {
			t.Fatal(err)
		}
	}
}

func call(phase, cli string, tok cyclestate.TokenUsage, status llmcalls.UsageStatus) llmcalls.Record {
	return llmcalls.Record{Phase: phase, Agent: phase, CLI: cli, TS: "2026-11-01T00:00:00Z", Tokens: tok, UsageStatus: status}
}

func TestWeightsCWU_DefaultWeightsFollowTheFormula(t *testing.T) {
	got := DefaultWeights().CWU(Tokens{Input: 1_000_000, Output: 1_000_000, CacheRead: 10_000_000, CacheWrite: 1_000_000})
	if want := 1 + 5 + 1 + 1.25; got != want {
		t.Fatalf("CWU = %v, want %v", got, want)
	}
}

func TestLoadWeights_OverrideKeepsTheOtherDefaultsAndAFamilyWithoutKeyDegrades(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"telemetry":{"token_weights":{"claude":{"cache_read":0}}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := LoadWeights(path)
	if err != nil {
		t.Fatal(err)
	}
	if w := set.For("claude-tmux"); w.CacheRead != 0 || w.Output != 5 {
		t.Fatalf("claude weights = %+v", w)
	}
	if w := set.For("agy-tmux"); w != DefaultWeights() {
		t.Fatalf("agy weights = %+v, want defaults", w)
	}
}

func TestLoadWeights_RefusesBadWeights(t *testing.T) {
	cases := map[string]error{
		`{"telemetry":{"token_weights":{"claude":{"cache_read":-1}}}}`: ErrNegativeWeight,
		`{"telemetry":{"token_weights":{"claude":{"bogus":1}}}}`:       ErrUnknownWeight,
	}
	for body, want := range cases {
		path := filepath.Join(t.TempDir(), "policy.json")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadWeights(path); !errors.Is(err, want) {
			t.Errorf("LoadWeights(%s) error = %v, want %v", body, err, want)
		}
	}
}

func TestLoadWeights_MissingPolicyGivesNoOverrides(t *testing.T) {
	set, err := LoadWeights(filepath.Join(t.TempDir(), "absent.json"))
	if err != nil || len(set) != 0 {
		t.Fatalf("set=%v err=%v, want none", set, err)
	}
}

func TestParseRange(t *testing.T) {
	if r, err := ParseRange("2044-2046"); err != nil || r != (Range{2044, 2046}) {
		t.Fatalf("got %v %v", r, err)
	}
	if r, err := ParseRange("7"); err != nil || r != (Range{7, 7}) {
		t.Fatalf("got %v %v", r, err)
	}
	for _, bad := range []string{"", "x", "5-3", "0-2"} {
		if _, err := ParseRange(bad); err == nil {
			t.Errorf("ParseRange(%q) must fail", bad)
		}
	}
}

func TestParseDimensions_UnknownIsNamed(t *testing.T) {
	dims, err := ParseDimensions("phase, profile")
	if err != nil || len(dims) != 2 {
		t.Fatalf("dims=%v err=%v", dims, err)
	}
	if _, err := ParseDimensions("phase,bogus"); !errors.Is(err, ErrUnknownDimension) {
		t.Fatalf("error = %v, want ErrUnknownDimension", err)
	}
}

func TestBuild_SplitLeavesNoRemainderAndUnsetValuesGroupTogether(t *testing.T) {
	dir := t.TempDir()
	m := llmcalls.UsageMeasured
	writeCycle(t, dir, 1, true,
		call("build", "claude-tmux", cyclestate.TokenUsage{Input: 10, CacheRead: 100}, m),
		call("build", "claude-tmux", cyclestate.TokenUsage{Input: 5, CacheRead: 50}, m),
		call("scout", "claude-tmux", cyclestate.TokenUsage{}, llmcalls.UsageUnavailable))
	rep, err := Build(dir, Selection{Last: 8}, []string{"phase", "profile"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var sum Tokens
	rows := 0
	for _, g := range rep.Groups {
		sum = sum.Add(g.Tokens)
		rows += g.Rows
		if g.Key["profile"] != Unset {
			t.Errorf("profile = %q, want %q", g.Key["profile"], Unset)
		}
	}
	if sum != rep.Totals || rows != rep.Rows || len(rep.Groups) != 2 {
		t.Fatalf("groups %+v do not partition %+v (rows %d)", rep.Groups, rep.Totals, rep.Rows)
	}
	if rep.UnmeasuredRows != 1 || rep.UnmeasuredShare != 1.0/3 {
		t.Fatalf("unmeasured %d share %v", rep.UnmeasuredRows, rep.UnmeasuredShare)
	}
}

func TestBuild_WaveBoundsAreInclusiveFloorsAndAWaveWithNoLandedCycleHasNoM2(t *testing.T) {
	dir := t.TempDir()
	m := llmcalls.UsageMeasured
	tok := cyclestate.TokenUsage{Input: 1_000_000}
	writeCycle(t, dir, 10, true, call("build", "claude-tmux", tok, m))
	writeCycle(t, dir, 11, false, call("build", "claude-tmux", tok, m))
	writeCycle(t, dir, 20, false, call("build", "claude-tmux", tok, m))
	for n, floor := range map[string]int{"1": 10, "2": 20} {
		body, _ := json.Marshal(map[string]any{"number": map[string]int{"1": 1, "2": 2}[n], "cycle_floor": floor})
		if err := os.MkdirAll(filepath.Join(dir, "waves"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "waves", "wave-"+n+".json"), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rep, err := Build(dir, Selection{Waves: &Range{1, 2}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Waves) != 2 || rep.Waves[0].Cycles != 2 || rep.Waves[0].Shipped != 1 {
		t.Fatalf("waves = %+v", rep.Waves)
	}
	if rep.Waves[0].M2 == nil || *rep.Waves[0].M2 != 2.0 {
		t.Fatalf("wave 1 M2 = %v, want 2.0", rep.Waves[0].M2)
	}
	if rep.Waves[1].M2 != nil {
		t.Fatalf("wave 2 M2 = %v, want nil", *rep.Waves[1].M2)
	}
	if _, err := Build(dir, Selection{Waves: &Range{8, 9}}, nil, nil); err == nil {
		t.Fatal("a wave range with no record must fail")
	}
}

func TestBuild_CycleRangeExcludesOthersAndLastKeepsTheNewest(t *testing.T) {
	dir := t.TempDir()
	m := llmcalls.UsageMeasured
	for id := 1; id <= 4; id++ {
		writeCycle(t, dir, id, false, call("build", "claude-tmux", cyclestate.TokenUsage{Input: id}, m))
	}
	rep, err := Build(dir, Selection{Cycles: &Range{2, 3}}, nil, nil)
	if err != nil || rep.Totals.Input != 5 {
		t.Fatalf("range: input=%d err=%v", rep.Totals.Input, err)
	}
	rep, err = Build(dir, Selection{Last: 2}, nil, nil)
	if err != nil || rep.Totals.Input != 7 {
		t.Fatalf("last: input=%d err=%v", rep.Totals.Input, err)
	}
}

func TestRender_PrintsShareCWUAndNotDefinedM2(t *testing.T) {
	rep := Report{Cycles: []int{1}, Rows: 8, UnmeasuredRows: 1, UnmeasuredShare: 0.125, CWU: 97, Waves: []Wave{{Wave: 143}}}
	var out bytes.Buffer
	Render(&out, rep)
	for _, want := range []string{"Unmeasured rows: 1/8 (12.5%)", "CWU 97.0 M", "wave 143 cycles 0 landed 0 CWU 0.0 M2 not defined"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

func TestLoadWeights_UnreadableAndMalformedPolicyAreNamed(t *testing.T) {
	if _, err := LoadWeights(t.TempDir()); err == nil {
		t.Fatalf("directory policy must fail, got %v", err)
	}
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{not json`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWeights(path); err == nil {
		t.Fatalf("malformed policy must fail, got %v", err)
	}
}

func TestParseDimensions_EmptyNamesAreSkipped(t *testing.T) {
	dims, err := ParseDimensions("phase,,profile,")
	if err != nil || len(dims) != 2 || dims[0] != "phase" || dims[1] != "profile" {
		t.Fatalf("dims=%v err=%v", dims, err)
	}
	if dims, err := ParseDimensions(""); err != nil || len(dims) != 0 {
		t.Fatalf("empty dims=%v err=%v", dims, err)
	}
}

func TestBuild_RunsPathThatIsNotADirectoryFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "runs"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(dir, Selection{Last: 1}, nil, nil); err == nil {
		t.Fatalf("a runs path that is a file must fail, got %v", err)
	}
}

func TestBuild_UnreadableLedgerFailsAndMissingRunJSONIsNotShipped(t *testing.T) {
	dir := t.TempDir()
	writeCycle(t, dir, 1, true)
	if err := os.Mkdir(filepath.Join(dir, "runs", "cycle-1", "llm-calls.ndjson"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(dir, Selection{Last: 1}, nil, nil); err == nil {
		t.Fatal("a ledger that cannot be read must fail the report")
	}
	other := t.TempDir()
	if err := os.MkdirAll(filepath.Join(other, "runs", "cycle-2"), 0o755); err != nil {
		t.Fatal(err)
	}
	rep, err := Build(other, Selection{Last: 1}, nil, nil)
	if err != nil || rep.Shipped != 0 || rep.M2 != nil || len(rep.Cycles) != 1 {
		t.Fatalf("shipped=%d m2=%v cycles=%v err=%v", rep.Shipped, rep.M2, rep.Cycles, err)
	}
}

func TestBuild_CorruptWaveRecordFails(t *testing.T) {
	dir := t.TempDir()
	writeCycle(t, dir, 1, false)
	if err := os.MkdirAll(filepath.Join(dir, "waves"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "waves", "wave-1.json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(dir, Selection{Waves: &Range{1, 1}}, nil, nil); err == nil {
		t.Fatal("a corrupt wave record must fail the report")
	}
}

func TestBuild_EveryDimensionKeysTheGroupAndEqualCWUOrdersByKey(t *testing.T) {
	dir := t.TempDir()
	m := llmcalls.UsageMeasured
	late := call("scout", "claude-tmux", cyclestate.TokenUsage{}, m)
	late.Profile, late.Purpose, late.Model = "p-b", "q-b", "m-b"
	early := call("audit", "claude-tmux", cyclestate.TokenUsage{}, m)
	early.Profile, early.Purpose, early.Model = "p-a", "q-a", "m-a"
	writeCycle(t, dir, 1, true, late, early)
	by := []string{"phase", "profile", "purpose", "cli", "family", "model"}
	rep, err := Build(dir, Selection{Last: 1}, by, nil)
	if err != nil || len(rep.Groups) != 2 {
		t.Fatalf("groups=%+v err=%v", rep.Groups, err)
	}
	first := rep.Groups[0].Key
	want := map[string]string{"phase": "audit", "profile": "p-a", "purpose": "q-a", "cli": "claude-tmux", "family": "claude", "model": "m-a"}
	for dim, v := range want {
		if first[dim] != v {
			t.Errorf("first group %s = %q, want %q", dim, first[dim], v)
		}
	}
	var out bytes.Buffer
	Render(&out, rep)
	if !strings.Contains(out.String(), "Split by phase,profile,purpose,cli,family,model") ||
		!strings.Contains(out.String(), "audit/p-a/q-a/claude-tmux/claude/m-a rows=1") {
		t.Fatalf("split lines missing:\n%s", out.String())
	}
}

func TestRender_PrintsM2AsANumberWhenDefined(t *testing.T) {
	two := 2.0
	var out bytes.Buffer
	Render(&out, Report{Cycles: []int{1}, M2: &two, Waves: []Wave{{Wave: 7, M2: &two}}})
	for _, want := range []string{"Overall M2 2.0", "wave 7 cycles 0 landed 0 CWU 0.0 M2 2.0"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}
