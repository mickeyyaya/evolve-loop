//go:build acs

package cycle2799

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

type row struct {
	cycle                 int
	phase, cli            string
	profile, purpose      string
	input, output, cr, cw int
	status                string
}

type tokenSet struct {
	Input      int `json:"input"`
	Output     int `json:"output"`
	CacheRead  int `json:"cache_read"`
	CacheWrite int `json:"cache_write"`
}

type group struct {
	Key    map[string]string `json:"key"`
	Rows   int               `json:"rows"`
	Tokens tokenSet          `json:"tokens"`
}

type waveLine struct {
	Wave    int      `json:"wave"`
	Cycles  int      `json:"cycles"`
	Shipped int      `json:"shipped"`
	CWU     float64  `json:"cwu_millions"`
	M2      *float64 `json:"m2_cwu_per_shipped"`
}

type reportJSON struct {
	Rows            int        `json:"rows"`
	UnmeasuredRows  int        `json:"unmeasured_rows"`
	UnmeasuredShare float64    `json:"unmeasured_share"`
	Totals          tokenSet   `json:"totals"`
	CWU             float64    `json:"cwu_millions"`
	M2              *float64   `json:"m2_cwu_per_shipped"`
	Waves           []waveLine `json:"waves"`
	Groups          []group    `json:"groups"`
}

type timingJSON struct {
	TotalTokens tokenSet `json:"total_tokens"`
}

const (
	unsetValue = "(unset)"
	measured   = "measured"
	missing    = "unavailable"
)

var (
	buildOnce   sync.Once
	builtBinary string
	buildOutput string
	buildCode   int
)

func evolveBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "evolve-cycle2799-")
		if err != nil {
			buildCode = -1
			buildOutput = err.Error()
			return
		}
		builtBinary = filepath.Join(dir, "evolve")
		stdout, stderr, code, _ := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "build", "-o", builtBinary, "./cmd/evolve")
		buildCode = code
		buildOutput = stdout + stderr
	})
	if buildCode != 0 {
		t.Fatalf("go build ./cmd/evolve exit %d\n%s", buildCode, acsassert.OutputTail(buildOutput, 40))
	}
	return builtBinary
}

func (r row) record(n int) map[string]any {
	status := r.status
	if status == "" {
		status = measured
	}
	rec := map[string]any{
		"schema_version": 2,
		"call_id":        fmt.Sprintf("c%d-%d", r.cycle, n),
		"ts":             "2026-11-01T00:00:00Z",
		"agent":          r.phase,
		"phase":          r.phase,
		"cli":            r.cli,
		"model":          "balanced",
		"attempt":        1,
		"cycle":          r.cycle,
		"tokens":         map[string]int{"input": r.input, "output": r.output, "cache_read": r.cr, "cache_write": r.cw},
		"source":         "transcript",
		"usage_status":   status,
		"tripwire":       false,
		"fill_pct":       0,
	}
	if r.profile != "" {
		rec["profile"] = r.profile
	}
	if r.purpose != "" {
		rec["purpose"] = r.purpose
	}
	return rec
}

func writeLedgers(t *testing.T, root string, rows []row) {
	t.Helper()
	perCycle := map[int][]string{}
	for i, r := range rows {
		line, err := json.Marshal(r.record(i))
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
		body := strings.Join(lines, "\n") + "\n"
		if err := os.WriteFile(filepath.Join(ws, "llm-calls.ndjson"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func writeJSONFile(t *testing.T, path string, v any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func rowSum(rows []row, pick func(row) int) int {
	sum := 0
	for _, r := range rows {
		sum += pick(r)
	}
	return sum
}

func cacheReadOf(r row) int { return r.cr }

func cyclesFixture() []row {
	const cli = "claude-tmux"
	return []row{
		{cycle: 2043, phase: "build", cli: cli, profile: "build", purpose: "first", input: 9_000_000, output: 9_000_000, cr: 90_000_000, cw: 9_000_000},
		{cycle: 2044, phase: "scout", cli: cli, profile: "scout", purpose: "first", input: 100, output: 5_000, cr: 3_000_000, cw: 200_000},
		{cycle: 2044, phase: "build", cli: cli, profile: "build", purpose: "first", input: 200, output: 9_000, cr: 5_500_000, cw: 300_000},
		{cycle: 2045, phase: "scout", cli: cli, profile: "scout", purpose: "first", input: 300, output: 7_000, cr: 2_750_000, cw: 100_000},
		{cycle: 2045, phase: "build", cli: cli, profile: "build", purpose: "first", input: 400, output: 11_000, cr: 6_000_000, cw: 400_000},
		{cycle: 2045, phase: "build", cli: cli, profile: "build", purpose: "retry", input: 500, output: 13_000, cr: 1_500_000, cw: 150_000},
		{cycle: 2046, phase: "scout", cli: cli, profile: "scout", purpose: "first", input: 600, output: 3_000, cr: 3_250_000, cw: 50_000},
		{cycle: 2046, phase: "build", cli: cli, profile: "build", purpose: "first", input: 700, output: 15_000, cr: 3_000_000, cw: 250_000},
		{cycle: 2046, phase: "tdd", cli: cli, input: 800, output: 17_000, cr: 1_250_000, cw: 120_000},
		{cycle: 2046, phase: "audit", cli: cli, profile: "audit", purpose: "first", status: missing},
		{cycle: 2047, phase: "build", cli: cli, profile: "build", purpose: "first", input: 9_000_000, output: 9_000_000, cr: 90_000_000, cw: 9_000_000},
	}
}

func inRange(rows []row, lo, hi int) []row {
	var kept []row
	for _, r := range rows {
		if r.cycle >= lo && r.cycle <= hi {
			kept = append(kept, r)
		}
	}
	return kept
}

func cyclesProject(t *testing.T) (root string, windowRows []row) {
	t.Helper()
	root = t.TempDir()
	rows := cyclesFixture()
	writeLedgers(t, root, rows)
	return root, inRange(rows, 2044, 2046)
}

func wavesFixture() []row {
	const cli = "claude-tmux"
	return []row{
		{cycle: 2999, phase: "build", cli: cli, profile: "build", purpose: "first", input: 50_000_000, cr: 100_000_000},
		{cycle: 3001, phase: "build", cli: cli, profile: "build", purpose: "first", input: 1_000_000, output: 2_000_000, cr: 100_000_000, cw: 4_000_000},
		{cycle: 3001, phase: "scout", cli: cli, profile: "scout", purpose: "first", input: 2_000_000, output: 1_000_000, cr: 50_000_000},
		{cycle: 3002, phase: "build", cli: cli, profile: "build", purpose: "retry", cr: 20_000_000},
		{cycle: 3003, phase: "build", cli: cli, profile: "build", purpose: "first", input: 6_000_000, output: 1_000_000, cr: 120_000_000, cw: 8_000_000},
		{cycle: 3004, phase: "build", cli: cli, profile: "build", purpose: "first", input: 3_000_000},
		{cycle: 3005, phase: "build", cli: cli, profile: "build", purpose: "first", input: 1_000_000, output: 2_000_000, cr: 40_000_000},
		{cycle: 3006, phase: "build", cli: cli, profile: "build", purpose: "first", cr: 10_000_000, cw: 4_000_000},
		{cycle: 3006, phase: "audit", cli: cli, profile: "audit", purpose: "first", status: missing},
		{cycle: 3007, phase: "build", cli: cli, profile: "build", purpose: "first", input: 50_000_000, cr: 100_000_000},
	}
}

func wavesProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeLedgers(t, root, wavesFixture())
	evolveDir := filepath.Join(root, ".evolve")
	for _, w := range []struct{ number, floor int }{{140, 2990}, {141, 3001}, {142, 3003}, {143, 3005}, {144, 3007}} {
		writeJSONFile(t, filepath.Join(evolveDir, "waves", fmt.Sprintf("wave-%d.json", w.number)), map[string]int{"number": w.number, "cycle_floor": w.floor})
	}
	for _, c := range []struct {
		cycle   int
		shipped bool
	}{{2999, true}, {3001, true}, {3002, false}, {3003, true}, {3004, false}, {3005, false}, {3006, false}, {3007, true}} {
		writeJSONFile(t, filepath.Join(evolveDir, "runs", fmt.Sprintf("cycle-%d", c.cycle), "run.json"), map[string]any{"shipped": c.shipped})
	}
	return root
}

func runReport(t *testing.T, root string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	full := append([]string{"tokens", "report", "--project-root", root}, args...)
	stdout, stderr, code, err := acsassert.SubprocessOutput(evolveBinary(t), full...)
	if code < 0 {
		t.Fatalf("evolve tokens report did not start: %v", err)
	}
	return stdout, stderr, code
}

func jsonReport(t *testing.T, root string, args ...string) reportJSON {
	t.Helper()
	full := append([]string{"--source", "llm-calls", "--json"}, args...)
	stdout, stderr, code := runReport(t, root, full...)
	if code != 0 {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
	var rep reportJSON
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("report is not JSON: %v\n%s", err, acsassert.OutputTail(stdout, 20))
	}
	return rep
}

func textReport(t *testing.T, root string, args ...string) string {
	t.Helper()
	full := append([]string{"--source", "llm-calls"}, args...)
	stdout, stderr, code := runReport(t, root, full...)
	if code != 0 {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
	return stdout
}

func lineWith(text string, needles ...string) (string, bool) {
	for _, line := range strings.Split(text, "\n") {
		matched := true
		for _, n := range needles {
			if !strings.Contains(line, n) {
				matched = false
				break
			}
		}
		if matched {
			return line, true
		}
	}
	return "", false
}

func wordAfter(line, marker string, skip int) string {
	fields := strings.Fields(line)
	for i, f := range fields {
		if f == marker && i+1+skip < len(fields) {
			return strings.Join(fields[i+1:i+2+skip], " ")
		}
	}
	return ""
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func writeTimingLedgers(t *testing.T, root string) {
	t.Helper()
	for cycle, cacheReads := range map[int][2]int{2044: {2_000_000, 4_000_000}, 2045: {2_000_000, 4_600_000}, 2046: {3_000_000, 3_000_000}} {
		entries := []map[string]any{
			{"phase": "scout", "verdict": "PASS", "attempt_count": 1, "tokens": map[string]int{"input": 10, "cache_read": cacheReads[0]}},
			{"phase": "build", "verdict": "PASS", "attempt_count": 1, "tokens": map[string]int{"input": 20, "cache_read": cacheReads[1]}},
		}
		writeJSONFile(t, filepath.Join(root, ".evolve", "runs", fmt.Sprintf("cycle-%d", cycle), "phase-timing.json"), entries)
	}
}

func TestC2799_001_CacheReadTotalEqualsRowSumOnCyclesFixture(t *testing.T) {
	root, window := cyclesProject(t)
	want := rowSum(window, cacheReadOf)
	if want != 26_250_000 {
		t.Fatalf("fixture drift: row sum %d, want 26250000", want)
	}
	rep := jsonReport(t, root, "--cycles", "2044-2046")
	if rep.Totals.CacheRead != want {
		t.Errorf("cache_read total = %d, want the row sum %d (cycles outside 2044-2046 must not count)", rep.Totals.CacheRead, want)
	}
	if rep.Totals.Input != rowSum(window, func(r row) int { return r.input }) ||
		rep.Totals.Output != rowSum(window, func(r row) int { return r.output }) ||
		rep.Totals.CacheWrite != rowSum(window, func(r row) int { return r.cw }) {
		t.Errorf("input/output/cache_write totals do not equal the row sums: %+v", rep.Totals)
	}
	if rep.Rows != len(window) {
		t.Errorf("rows = %d, want %d", rep.Rows, len(window))
	}
	text := textReport(t, root, "--cycles", "2044-2046")
	if !strings.Contains(text, "26250000") && !strings.Contains(text, "26.25") {
		t.Errorf("text report does not print the cache-read total 26.25 M:\n%s", acsassert.OutputTail(text, 30))
	}
}

func TestC2799_002_TimingSourceStillReportsItsOwnView(t *testing.T) {
	root, _ := cyclesProject(t)
	writeTimingLedgers(t, root)
	stdout, stderr, code := runReport(t, root, "--source", "timing", "--last", "8", "--json")
	if code != 0 {
		t.Fatalf("--source timing exit %d: %s", code, stderr)
	}
	var timing timingJSON
	if err := json.Unmarshal([]byte(stdout), &timing); err != nil {
		t.Fatalf("timing view is not JSON: %v\n%s", err, stdout)
	}
	if timing.TotalTokens.CacheRead != 18_600_000 {
		t.Errorf("timing view cache_read = %d, want 18600000 (the old view stays as --source timing)", timing.TotalTokens.CacheRead)
	}
	rep := jsonReport(t, root, "--cycles", "2044-2046")
	if rep.Totals.CacheRead != 26_250_000 {
		t.Errorf("llm-calls view cache_read = %d, want 26250000 on the same cycles", rep.Totals.CacheRead)
	}
	_, badStderr, badCode := runReport(t, root, "--source", "no-such-source", "--json")
	if badCode == 0 {
		t.Errorf("an unknown --source must exit non-zero")
	}
	if !strings.Contains(badStderr, "no-such-source") {
		t.Errorf("stderr must name the unknown source, got %q", badStderr)
	}
}

func TestC2799_003_ByPhaseProfilePurposeSplitsTotalWithNoRemainder(t *testing.T) {
	root, window := cyclesProject(t)
	rep := jsonReport(t, root, "--cycles", "2044-2046", "--by", "phase,profile,purpose")
	var sum tokenSet
	rowsInGroups := 0
	byKey := map[string]group{}
	for _, g := range rep.Groups {
		if len(g.Key) != 3 {
			t.Errorf("group key %v must carry exactly phase, profile and purpose", g.Key)
		}
		sum.Input += g.Tokens.Input
		sum.Output += g.Tokens.Output
		sum.CacheRead += g.Tokens.CacheRead
		sum.CacheWrite += g.Tokens.CacheWrite
		rowsInGroups += g.Rows
		byKey[g.Key["phase"]+"|"+g.Key["profile"]+"|"+g.Key["purpose"]] = g
	}
	if sum != rep.Totals {
		t.Errorf("groups sum to %+v, totals are %+v: the split leaves a remainder", sum, rep.Totals)
	}
	if rowsInGroups != len(window) {
		t.Errorf("groups hold %d rows, the window has %d", rowsInGroups, len(window))
	}
	if len(rep.Groups) != 5 {
		t.Errorf("groups = %d, want 5 distinct (phase, profile, purpose) tuples", len(rep.Groups))
	}
	cases := map[string]int{
		"scout|scout|first":                    9_000_000,
		"build|build|first":                    14_500_000,
		"build|build|retry":                    1_500_000,
		"tdd|" + unsetValue + "|" + unsetValue: 1_250_000,
		"audit|audit|first":                    0,
	}
	for key, wantCacheRead := range cases {
		g, ok := byKey[key]
		if !ok {
			t.Errorf("missing group %q (rows with an empty profile or purpose land under %q)", key, unsetValue)
			continue
		}
		if g.Tokens.CacheRead != wantCacheRead {
			t.Errorf("group %q cache_read = %d, want %d", key, g.Tokens.CacheRead, wantCacheRead)
		}
	}
}

func TestC2799_004_BySingleDimensionSplitsAndUnknownDimensionIsRejected(t *testing.T) {
	root, _ := cyclesProject(t)
	rep := jsonReport(t, root, "--cycles", "2044-2046", "--by", "phase")
	sumCacheRead := 0
	for _, g := range rep.Groups {
		sumCacheRead += g.Tokens.CacheRead
	}
	if len(rep.Groups) != 4 {
		t.Errorf("--by phase gave %d groups, want 4 (scout, build, tdd, audit)", len(rep.Groups))
	}
	if sumCacheRead != rep.Totals.CacheRead || sumCacheRead != 26_250_000 {
		t.Errorf("--by phase cache_read sums to %d, totals %d, want 26250000", sumCacheRead, rep.Totals.CacheRead)
	}
	_, stderr, code := runReport(t, root, "--source", "llm-calls", "--cycles", "2044-2046", "--by", "phase,bogus-dimension")
	if code == 0 {
		t.Errorf("an unknown --by dimension must exit non-zero")
	}
	if !strings.Contains(stderr, "bogus-dimension") {
		t.Errorf("stderr must name the unknown dimension, got %q", stderr)
	}
}

func TestC2799_005_WaveWithNoLandedCycleHasM2NotDefined(t *testing.T) {
	root := wavesProject(t)
	rep := jsonReport(t, root, "--waves", "141-143")
	var wave143 *waveLine
	for i := range rep.Waves {
		if rep.Waves[i].Wave == 143 {
			wave143 = &rep.Waves[i]
		}
	}
	if wave143 == nil {
		t.Fatalf("no wave 143 entry in %+v", rep.Waves)
	}
	if wave143.Shipped != 0 {
		t.Fatalf("fixture drift: wave 143 shipped = %d, want 0", wave143.Shipped)
	}
	if wave143.M2 != nil {
		t.Errorf("wave 143 m2_cwu_per_shipped = %v, want null (not defined), never 0", *wave143.M2)
	}
	text := textReport(t, root, "--waves", "141-143")
	line, ok := lineWith(text, "wave 143", "M2")
	if !ok {
		t.Fatalf("no text line for wave 143 with M2:\n%s", acsassert.OutputTail(text, 30))
	}
	if got := wordAfter(line, "M2", 1); got != "not defined" {
		t.Errorf("wave 143 line prints M2 as %q, want \"not defined\": %s", got, line)
	}
}

func TestC2799_006_WavesWithLandedCyclesPrintM2AsNumbers(t *testing.T) {
	root := wavesProject(t)
	rep := jsonReport(t, root, "--waves", "141-143")
	want := map[int]float64{141: 40.0, 142: 36.0}
	for _, w := range rep.Waves {
		expected, ok := want[w.Wave]
		if !ok {
			continue
		}
		if w.M2 == nil || !near(*w.M2, expected) {
			t.Errorf("wave %d m2 = %v, want %.1f (CWU of the wave / its landed cycles)", w.Wave, w.M2, expected)
		}
		if w.Shipped != 1 {
			t.Errorf("wave %d shipped = %d, want 1", w.Wave, w.Shipped)
		}
	}
	if rep.M2 == nil || !near(*rep.M2, 48.5) {
		t.Errorf("overall m2 = %v, want 48.5 (97.0 CWU over 2 landed cycles)", rep.M2)
	}
	text := textReport(t, root, "--waves", "141-143")
	line, ok := lineWith(text, "wave 141", "M2")
	if !ok || wordAfter(line, "M2", 0) != "40.0" {
		t.Errorf("wave 141 text line must print M2 40.0, got %q", line)
	}
}

func TestC2799_007_ReportPrintsTheShareOfUnmeasuredRows(t *testing.T) {
	root := wavesProject(t)
	rep := jsonReport(t, root, "--waves", "141-143")
	if rep.Rows != 8 || rep.UnmeasuredRows != 1 || !near(rep.UnmeasuredShare, 0.125) {
		t.Errorf("rows=%d unmeasured=%d share=%v, want 8, 1, 0.125", rep.Rows, rep.UnmeasuredRows, rep.UnmeasuredShare)
	}
	text := textReport(t, root, "--waves", "141-143")
	if _, ok := lineWith(strings.ToLower(text), "unmeasured", "12.5%"); !ok {
		t.Errorf("text report must print the unmeasured share 12.5%%:\n%s", acsassert.OutputTail(text, 30))
	}
	cleanRoot := t.TempDir()
	writeLedgers(t, cleanRoot, []row{{cycle: 5, phase: "build", cli: "claude-tmux", profile: "build", purpose: "first", input: 10}})
	cleanText := textReport(t, cleanRoot, "--cycles", "5-5")
	if _, ok := lineWith(strings.ToLower(cleanText), "unmeasured", "0.0%"); !ok {
		t.Errorf("a ledger with no unmeasured rows must still print the share as 0.0%%:\n%s", cleanText)
	}
}

func TestC2799_008_DefaultWeightsGive97CWUOnWavesFixture(t *testing.T) {
	root := wavesProject(t)
	rep := jsonReport(t, root, "--waves", "141-143")
	if !near(rep.CWU, 97.0) {
		t.Errorf("cwu_millions = %v, want 97.0 (waves 140 and 144 must not count)", rep.CWU)
	}
	text := textReport(t, root, "--waves", "141-143")
	if _, ok := lineWith(text, "CWU", "97.0"); !ok {
		t.Errorf("text report must print CWU 97.0:\n%s", acsassert.OutputTail(text, 30))
	}
	perWave := map[int]float64{141: 40.0, 142: 36.0, 143: 21.0}
	for _, w := range rep.Waves {
		if want, ok := perWave[w.Wave]; ok && !near(w.CWU, want) {
			t.Errorf("wave %d cwu = %v, want %.1f", w.Wave, w.CWU, want)
		}
	}
	if len(rep.Waves) != 3 {
		t.Errorf("waves = %d, want 3 (141, 142, 143)", len(rep.Waves))
	}
}

func TestC2799_009_PolicyWeightOverrideChangesTheCWU(t *testing.T) {
	root := wavesProject(t)
	writeJSONFile(t, filepath.Join(root, ".evolve", "policy.json"),
		map[string]any{"telemetry": map[string]any{"token_weights": map[string]any{"claude": map[string]any{"cache_read": 0}}}})
	rep := jsonReport(t, root, "--waves", "141-143")
	if !near(rep.CWU, 63.0) {
		t.Errorf("cwu_millions = %v, want 63.0 (97.0 minus 340 M cache reads at the default 0.1 weight)", rep.CWU)
	}
	if rep.Totals.CacheRead != 340_000_000 {
		t.Errorf("raw cache_read = %d, want 340000000: the raw counts stay beside the CWU", rep.Totals.CacheRead)
	}
}

func TestC2799_010_RowOfFamilyWithoutPolicyKeyUsesDefaultWeights(t *testing.T) {
	root := t.TempDir()
	writeLedgers(t, root, []row{{cycle: 7, phase: "build", cli: "agy-tmux", profile: "build", purpose: "first", input: 1_000_000}})
	rep := jsonReport(t, root, "--cycles", "7-7")
	if !near(rep.CWU, 1.0) {
		t.Errorf("cwu_millions = %v, want 1.0: an agy-tmux row resolves to a family with no policy key and must degrade to the default weights", rep.CWU)
	}
}

// acs-predicate: config-check
func TestC2799_011_NewPackageIsEnrolledInTheApicoverGate(t *testing.T) {
	goDir := acsassert.GoModuleDir(t)
	if !acsassert.FileContains(t, filepath.Join(goDir, ".apicover-enforce"), "./internal/tokenreport") {
		t.Errorf("go/.apicover-enforce must list ./internal/tokenreport")
	}
	named := filepath.Join(goDir, "internal", "tokenreport", "apicover_named_test.go")
	if !acsassert.FileExists(t, named) {
		t.Fatalf("%s must name every exported symbol of the package", named)
	}
	exported := regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?([A-Z]\w*)\(`)
	entries, err := os.ReadDir(filepath.Join(goDir, "internal", "tokenreport"))
	if err != nil {
		t.Fatal(err)
	}
	namedSource, err := os.ReadFile(named)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(goDir, "internal", "tokenreport", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range exported.FindAllStringSubmatch(string(src), -1) {
			if !strings.Contains(string(namedSource), m[1]) {
				t.Errorf("apicover_named_test.go does not name exported function %s of %s", m[1], e.Name())
			}
		}
	}
}
