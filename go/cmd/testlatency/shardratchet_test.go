package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	evolvePkg  = "github.com/mickeyyaya/evolve-loop/go/cmd/evolve"
	stepOrigin = "2026-12-01T00:00:00Z"
)

type labelRun struct {
	shard string
	wall  float64
	start float64
	tests int
}

func stampAt(offset float64) string {
	origin, _ := time.Parse(time.RFC3339, stepOrigin)
	return origin.Add(time.Duration(offset * float64(time.Second))).UTC().Format(time.RFC3339Nano)
}

func labelStream(pkg string, runs ...labelRun) string {
	var b strings.Builder
	for _, r := range runs {
		shard := ""
		if r.shard != "" {
			shard = fmt.Sprintf(`,"Shard":%q`, r.shard)
		}
		fmt.Fprintf(&b, `{"Time":%q,"Action":"start","Package":%q%s}`+"\n", stampAt(r.start), pkg, shard)
		for i := 0; i < r.tests; i++ {
			fmt.Fprintf(&b, `{"Action":"pass","Package":%q%s,"Test":"TestOf%s%d","Elapsed":1}`+"\n", pkg, shard, r.shard, i)
		}
		fmt.Fprintf(&b, `{"Time":%q,"Action":"pass","Package":%q%s,"Elapsed":%v}`+"\n", stampAt(r.start+r.wall), pkg, shard, r.wall)
	}
	return b.String()
}

func chainRatchet(t *testing.T) string {
	t.Helper()
	return writeRatchetFile(t, fmt.Sprintf(`{"packages":{"cmd/evolve":{"class":"medium","p90":178.07}},"min_timeout_margin":{%q:"10m"}}`, runtime.GOOS))
}

func ratchetArgs(t *testing.T, extra ...string) []string {
	t.Helper()
	return append([]string{"-ratchet", chainRatchet(t), "-rusage", emptyRusage(t), "-test-timeout", "30m"}, extra...)
}

func chainArgs(t *testing.T) []string {
	return ratchetArgs(t, "-step-limit", "45m", "-step-start", stepOrigin)
}

func TestParse_KeysEachResultByPackageAndShard(t *testing.T) {
	t.Parallel()
	rep, err := Parse(strings.NewReader(labelStream(evolvePkg, labelRun{"a-j", 100, 0, 2}, labelRun{"rest", 300, 100, 3})))
	if err != nil || len(rep.Packages) != 2 {
		t.Fatalf("Parse = %+v, %v, want two labels", rep, err)
	}
	byShard := map[string]pkgStat{}
	for _, p := range rep.Packages {
		byShard[p.Shard] = p
	}
	if a, r := byShard["a-j"], byShard["rest"]; a.Wall != 100 || a.NumTests != 2 || r.Wall != 300 || r.NumTests != 3 || a.Pkg != evolvePkg || r.Pkg != evolvePkg {
		t.Errorf("labels = %+v", byShard)
	}
	if got := byShard["rest"].Start; !got.Equal(mustTime(stampAt(100))) {
		t.Errorf("the start of a label is the time of its first event: %v", got)
	}
}

func mustTime(s string) time.Time {
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		panic(err)
	}
	return v
}

func TestParse_TwoResultsForOneLabelFailAndNameIt(t *testing.T) {
	t.Parallel()
	stream := labelStream(evolvePkg, labelRun{"a-j", 100, 0, 1}, labelRun{"a-j", 200, 100, 1})
	code, _, errOut := runWith(stream)
	if code != 2 || !strings.Contains(errOut, "cmd/evolve") || !strings.Contains(errOut, "a-j") {
		t.Errorf("exit %d stderr %q, want 2 naming cmd/evolve and a-j", code, errOut)
	}
	if code, _, errOut := runWith(stream, "tighten", "-ratchet", chainRatchet(t)); code != 2 || !strings.Contains(errOut, "a-j") {
		t.Errorf("tighten: exit %d stderr %q, want 2 naming a-j", code, errOut)
	}
	if _, err := Parse(strings.NewReader(stream)); err == nil {
		t.Error("Parse must refuse two results for one label")
	}
	if code, _, errOut := runWith(labelStream(evolvePkg, labelRun{"a-j", 100, 0, 1}, labelRun{"rest", 200, 100, 1})); code != 0 {
		t.Errorf("two labels of one package are fine: exit %d %s", code, errOut)
	}
}

func TestRatchet_EachShardMeetsTheMarginOnItsOwn(t *testing.T) {
	t.Parallel()
	stream := labelStream(evolvePkg, labelRun{"rest", 1250, 0, 1}, labelRun{"a-j", 700, 1250, 1})
	code, _, errOut := runWith(stream, ratchetArgs(t, "-step-limit", "9999h", "-step-start", stepOrigin)...)
	if code != 1 || !strings.Contains(errOut, "shard rest") || strings.Contains(errOut, "shard a-j") {
		t.Errorf("exit %d stderr %q, want 1 naming only shard rest", code, errOut)
	}
	if !strings.Contains(errOut, "TestOfrest0") || strings.Contains(errOut, "TestOfa-j0") {
		t.Errorf("stderr %q, want the slowest tests of shard rest and none of shard a-j", errOut)
	}
	fine := labelStream(evolvePkg, labelRun{"rest", 1100, 0, 1}, labelRun{"a-j", 700, 1100, 1})
	if code, _, errOut := runWith(fine, ratchetArgs(t, "-step-limit", "9999h", "-step-start", stepOrigin)...); code != 0 {
		t.Errorf("both labels at 600s of margin or more: exit %d %s", code, errOut)
	}
	over := labelStream(evolvePkg, labelRun{"rest", 1801, 0, 1}, labelRun{"a-j", 700, 1801, 1})
	if code, _, errOut := runWith(over, ratchetArgs(t, "-step-limit", "9999h", "-step-start", stepOrigin)...); code != 1 || !strings.Contains(errOut, "shard rest ran 1801.00s, above the go test timeout") {
		t.Errorf("a label over the timeout: exit %d %q", code, errOut)
	}
}

func TestRatchet_AShardWithNoTestFailsAndNamesIt(t *testing.T) {
	t.Parallel()
	stream := labelStream(evolvePkg, labelRun{"a-j", 100, 0, 0}, labelRun{"rest", 100, 100, 2})
	code, _, errOut := runWith(stream, chainArgs(t)...)
	if code != 1 || !strings.Contains(errOut, "shard a-j") || !strings.Contains(errOut, "no test") || strings.Contains(errOut, "shard rest") {
		t.Errorf("exit %d stderr %q, want 1 naming only shard a-j with no test", code, errOut)
	}
}

func TestRatchet_AnUnshardedPackageWithNoTestEventsStillPasses(t *testing.T) {
	t.Parallel()
	code, _, errOut := runWith(labelStream(evolvePkg, labelRun{"", 100, 0, 0}), ratchetArgs(t)...)
	if code != 0 {
		t.Errorf("exit %d stderr %q, want 0", code, errOut)
	}
}

func TestRatchet_ThePackageWatchSumsTheLabelWalls(t *testing.T) {
	t.Parallel()
	stream := labelStream(evolvePkg, labelRun{"a-j", 150, 0, 1}, labelRun{"rest", 150, 150, 1})
	code, out, errOut := runWith(stream, chainArgs(t)...)
	if code != 0 {
		t.Fatalf("exit %d stderr %q", code, errOut)
	}
	if section := out[strings.Index(out, warnHeading):]; !strings.Contains(section, "| cmd/evolve | 178.07 | 300.00 |") {
		t.Errorf("want one row with the summed wall 300.00:\n%s", section)
	}
	quiet := labelStream(evolvePkg, labelRun{"a-j", 100, 0, 1}, labelRun{"rest", 100, 100, 1})
	_, out, _ = runWith(quiet, chainArgs(t)...)
	if section := out[strings.Index(out, warnHeading):]; !strings.Contains(section, "_(none)_") {
		t.Errorf("a sum of 200s is under the watch:\n%s", section)
	}
}

func TestTighten_LowersTheRecordByThePackageSum(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		wall float64
		want float64
	}{{100, 178.07}, {60, 120}} {
		path := chainRatchet(t)
		stream := labelStream(evolvePkg, labelRun{"a-j", c.wall, 0, 1}, labelRun{"rest", c.wall, c.wall, 1})
		if code, _, errOut := runWith(stream, "tighten", "-ratchet", path); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut)
		}
		rf, err := loadRatchet(path)
		if err != nil || rf.Packages["cmd/evolve"].P90 != c.want {
			t.Errorf("labels of %vs: p90 = %v, %v, want %v", c.wall, rf.Packages["cmd/evolve"].P90, err, c.want)
		}
	}
}

func TestTighten_KeepsTheRecordWhenOneLabelOfThePackageHasNoResult(t *testing.T) {
	t.Parallel()
	path := chainRatchet(t)
	stream := labelStream(evolvePkg, labelRun{"a-j", 10, 0, 1}) + fmt.Sprintf(`{"Time":%q,"Action":"start","Package":%q,"Shard":"rest"}`+"\n", stampAt(10), evolvePkg)
	if code, _, errOut := runWith(stream, "tighten", "-ratchet", path); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if rf, err := loadRatchet(path); err != nil || rf.Packages["cmd/evolve"].P90 != 178.07 {
		t.Errorf("a hung shard must not lower the record: %+v, %v", rf.Packages["cmd/evolve"], err)
	}
}

func TestRatchet_AChainOverTheStepBudgetFailsAndNamesThePackage(t *testing.T) {
	t.Parallel()
	over := labelStream(evolvePkg, labelRun{"a-j", 1000, 144, 1}, labelRun{"rest", 1150, 600, 1})
	code, _, errOut := runWith(over, chainArgs(t)...)
	if code != 1 || !strings.Contains(errOut, "cmd/evolve") || !strings.Contains(errOut, "550.00s") || !strings.Contains(errOut, "step limit") {
		t.Errorf("exit %d stderr %q, want 1 naming cmd/evolve, 550.00s and the step limit", code, errOut)
	}
	within := labelStream(evolvePkg, labelRun{"a-j", 1000, 144, 1}, labelRun{"rest", 1000, 600, 1})
	if code, _, errOut := runWith(within, chainArgs(t)...); code != 0 {
		t.Errorf("700s left to the step limit: exit %d %s", code, errOut)
	}
	exact := labelStream(evolvePkg, labelRun{"a-j", 1000, 144, 1}, labelRun{"rest", 1100, 600, 1})
	if code, _, errOut := runWith(exact, chainArgs(t)...); code != 0 {
		t.Errorf("exactly 600s left to the step limit meets the margin of 600s: exit %d %s", code, errOut)
	}
}

func TestRatchet_AShardThatStartsTooLateForItsTimeoutFails(t *testing.T) {
	t.Parallel()
	late := labelStream(evolvePkg, labelRun{"a-j", 100, 144, 1}, labelRun{"rest", 100, 950, 1})
	code, _, errOut := runWith(late, chainArgs(t)...)
	if code != 1 || !strings.Contains(errOut, "cmd/evolve") || !strings.Contains(errOut, "shard rest") || strings.Contains(errOut, "shard a-j") {
		t.Errorf("exit %d stderr %q, want 1 naming shard rest only", code, errOut)
	}
	early := labelStream(evolvePkg, labelRun{"a-j", 100, 144, 1}, labelRun{"rest", 100, 850, 1})
	if code, _, errOut := runWith(early, chainArgs(t)...); code != 0 {
		t.Errorf("rest at 850s: exit %d %s", code, errOut)
	}
	exact := labelStream(evolvePkg, labelRun{"a-j", 100, 144, 1}, labelRun{"rest", 100, 900, 1})
	if code, _, _ := runWith(exact, chainArgs(t)...); code != 1 {
		t.Errorf("a start at 900s leaves no room before the step limit: exit %d, want 1", code)
	}
}

func TestRatchet_AShardedStreamWithoutTheStepParametersExitsTwo(t *testing.T) {
	t.Parallel()
	stream := labelStream(evolvePkg, labelRun{"a-j", 100, 0, 1}, labelRun{"rest", 100, 100, 1})
	for name, extra := range map[string][]string{
		"no parameter":      nil,
		"empty step limit":  {"-step-limit", "", "-step-start", stepOrigin},
		"empty step start":  {"-step-limit", "45m", "-step-start", ""},
		"only the limit":    {"-step-limit", "45m"},
		"only the start":    {"-step-start", stepOrigin},
		"a bad step limit":  {"-step-limit", "soon", "-step-start", stepOrigin},
		"a bad step start":  {"-step-limit", "45m", "-step-start", "yesterday"},
		"a negative limit":  {"-step-limit", "-5m", "-step-start", stepOrigin},
		"a zero step limit": {"-step-limit", "0s", "-step-start", stepOrigin},
	} {
		code, _, errOut := runWith(stream, ratchetArgs(t, extra...)...)
		if code != 2 || !strings.Contains(errOut, "-step-") {
			t.Errorf("%s: exit %d stderr %q, want 2 naming a -step- parameter", name, code, errOut)
		}
	}
}

func TestRatchet_AShardedLabelWithoutAnEventTimeExitsTwo(t *testing.T) {
	t.Parallel()
	stream := `{"Action":"pass","Package":"p","Shard":"a-j","Test":"TestX","Elapsed":1}` + "\n" + `{"Action":"pass","Package":"p","Shard":"a-j","Elapsed":1}` + "\n"
	code, _, errOut := runWith(stream, chainArgs(t)...)
	if code != 2 || !strings.Contains(errOut, "a-j") || !strings.Contains(errOut, "Time") {
		t.Errorf("exit %d stderr %q, want 2 naming the label and Time", code, errOut)
	}
}

func TestRatchet_AnUnshardedStreamTakesEmptyStepParameters(t *testing.T) {
	t.Parallel()
	stream := labelStream(evolvePkg, labelRun{"", 100, 0, 1})
	if code, _, errOut := runWith(stream, ratchetArgs(t, "-step-limit", "", "-step-start", "")...); code != 0 {
		t.Errorf("exit %d stderr %q, want 0", code, errOut)
	}
	if code, _, errOut := runWith(stream, chainArgs(t)...); code != 0 {
		t.Errorf("an unsharded stream with both parameters: exit %d stderr %q, want 0", code, errOut)
	}
}

func TestRatchet_TheCPUJudgeSumsTheRecordsOfAShardedPackage(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "rusage.ndjson")
	body := `{"package":"` + evolvePkg + `","user_s":10,"system_s":5}` + "\n" + `{"package":"` + evolvePkg + `","user_s":20,"system_s":5}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cpu, err := loadRusage(path)
	if err != nil || cpu["cmd/evolve"] != 40 {
		t.Errorf("cpu = %v, %v, want cmd/evolve = 40", cpu, err)
	}
}
