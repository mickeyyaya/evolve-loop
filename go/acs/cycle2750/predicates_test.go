//go:build acs

package cycle2750

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/phasestream"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	bridgePkg       = "./internal/bridge"
	claudeSpan      = "TestChannelE2E_RealFixtures_ClaudeSpan"
	producerStarved = "TestChannelE2E_RealFixtures_ClaudeSpan_ProducerStarved"
	hostLagFamily   = "TestChannelE2E_RealFixtures_ClaudeSpan_UnderHostLag"
	stressRuns      = 20
	stressTimeout   = 12 * time.Minute
	maxBackstopMins = 5
	injectLine      = `{"evolve_channel":"inject_applied","corr_id":"c1"}`
	idleLine        = `{"evolve_channel":"idle_reached","corr_id":"c1"}`
	answerLine      = `{"type":"assistant","message":{"content":[{"type":"text","text":"tmux is a terminal multiplexer"}]}}`
	answerText      = "tmux is a terminal multiplexer"
)

var harnessFiles = []string{"channel_e2e_test.go", "channel_e2e_load_test.go"}

var injectedLagVars = map[string]bool{"lagBeforeIdle": true, "lagAfterIdle": true}

func holdCPU(t *testing.T) (release func() int64) {
	t.Helper()
	stop := make(chan struct{})
	counts := make(chan int64, runtime.NumCPU()*3)
	var running sync.WaitGroup
	for i := 0; i < runtime.NumCPU()*3; i++ {
		running.Add(1)
		go func() {
			defer running.Done()
			var n int64
			for {
				select {
				case <-stop:
					counts <- n
					return
				default:
					n++
				}
			}
		}()
	}
	return func() int64 {
		close(stop)
		running.Wait()
		close(counts)
		var total int64
		for n := range counts {
			total += n
		}
		return total
	}
}

func goTestBesideLoad(t *testing.T, args ...string) (out string, code int) {
	t.Helper()
	release := holdCPU(t)
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(filepath.Join(acsassert.RepoRoot(t), "go"), "go", append([]string{"test", "-v"}, args...)...)
	if spins := release(); spins == 0 {
		t.Fatal("the CPU load never ran: a run beside it would prove nothing about a loaded host")
	}
	return stdout + stderr, code
}

func passLines(out, name string) int {
	return strings.Count(out, "--- PASS: "+name+" (")
}

type pollWriter struct {
	dir    string
	stdout string
	stderr string
}

func newPollWriter(t *testing.T) *pollWriter {
	t.Helper()
	dir := t.TempDir()
	w := &pollWriter{dir: dir, stdout: filepath.Join(dir, "tdd-stdout.log"), stderr: filepath.Join(dir, "tdd-stderr.log")}
	if err := os.WriteFile(w.stdout, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.stderr, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *pollWriter) append(t *testing.T, path string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, ln := range lines {
		if _, err := f.WriteString(ln + "\n"); err != nil {
			t.Fatal(err)
		}
	}
}

func (w *pollWriter) normalizer(sink *bytes.Buffer) *phasestream.Normalizer {
	frozen := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	return phasestream.NewNormalizer(phasestream.NormalizerConfig{
		Source:     phasestream.Source{Producer: "normalizer", CLI: "claude-tmux", Cycle: 1, Phase: "build", Agent: "build"},
		TraceID:    "trace-1",
		StdoutPath: w.stdout,
		StderrPath: w.stderr,
		Sink:       sink,
		Now:        func() time.Time { return frozen },
	})
}

func spanTexts(envs []phasestream.Envelope) (texts []string, closed bool) {
	var lo, hi int64
	for _, e := range envs {
		if e.Kind == phasestream.KindCorrelation && e.Data["sub"] == "response_complete" {
			lo, hi = e.Data["start_seq"].(int64), e.Data["end_seq"].(int64)
			closed = true
		}
	}
	for _, e := range envs {
		if e.Kind == phasestream.KindAssistantText && e.Seq >= lo && e.Seq <= hi {
			texts = append(texts, e.Data["text"].(string))
		}
	}
	return texts, closed
}

func pollAll(t *testing.T, n *phasestream.Normalizer, polls int) []phasestream.Envelope {
	t.Helper()
	var all []phasestream.Envelope
	for i := 0; i < polls; i++ {
		envs, err := n.Poll()
		if err != nil {
			t.Fatalf("Poll: %v", err)
		}
		all = append(all, envs...)
	}
	return all
}

func TestC2750_001_AnAnswerThatLandsInThePollOfItsRequestStaysInTheSpan(t *testing.T) {
	cases := []struct {
		name  string
		stage func(t *testing.T, w *pollWriter, n *phasestream.Normalizer) []phasestream.Envelope
	}{
		{
			name: "request_answer_and_idle_land_in_one_poll",
			stage: func(t *testing.T, w *pollWriter, n *phasestream.Normalizer) []phasestream.Envelope {
				w.append(t, w.stderr, injectLine)
				w.append(t, w.stdout, answerLine)
				w.append(t, w.stderr, idleLine)
				return pollAll(t, n, 1)
			},
		},
		{
			name: "request_and_answer_land_in_one_poll_idle_in_the_next",
			stage: func(t *testing.T, w *pollWriter, n *phasestream.Normalizer) []phasestream.Envelope {
				w.append(t, w.stderr, injectLine)
				w.append(t, w.stdout, answerLine)
				first := pollAll(t, n, 1)
				w.append(t, w.stderr, idleLine)
				return append(first, pollAll(t, n, 1)...)
			},
		},
		{
			name: "request_in_an_earlier_poll_answer_and_idle_in_one_poll",
			stage: func(t *testing.T, w *pollWriter, n *phasestream.Normalizer) []phasestream.Envelope {
				w.append(t, w.stderr, injectLine)
				first := pollAll(t, n, 1)
				w.append(t, w.stdout, answerLine)
				w.append(t, w.stderr, idleLine)
				return append(first, pollAll(t, n, 1)...)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := newPollWriter(t)
			envs := tc.stage(t, w, w.normalizer(&bytes.Buffer{}))
			texts, closed := spanTexts(envs)
			if !closed {
				t.Fatalf("C2750_001: no response_complete envelope; the span never closed")
			}
			if len(texts) != 1 || texts[0] != answerText {
				t.Errorf("C2750_001: response span texts = %q, want [%q]: the answer landed in the span of its own request and was lost", texts, answerText)
			}
		})
	}
}

func TestC2750_002_ASpanThatNeverCloses_EmitsNoResponseComplete(t *testing.T) {
	w := newPollWriter(t)
	n := w.normalizer(&bytes.Buffer{})
	w.append(t, w.stderr, injectLine)
	w.append(t, w.stdout, answerLine)
	_, closed := spanTexts(pollAll(t, n, 2))
	if closed {
		t.Errorf("C2750_002: response_complete emitted with no idle_reached: the fix closed a span the pane never ended")
	}
}

func TestC2750_003_ASpanOfAnIdleThatHasNoRequestIsNotInvented(t *testing.T) {
	w := newPollWriter(t)
	n := w.normalizer(&bytes.Buffer{})
	w.append(t, w.stdout, answerLine)
	w.append(t, w.stderr, idleLine)
	if _, closed := spanTexts(pollAll(t, n, 2)); closed {
		t.Errorf("C2750_003: response_complete emitted for a corr_id that never had inject_applied")
	}
}

func TestC2750_004_TheStarvedProducerReproducerExistsAndPasses(t *testing.T) {
	out, code := goTestBesideLoad(t, "-race", "-count=1", "-run", "^"+producerStarved+"$", bridgePkg)
	if code != 0 {
		t.Errorf("C2750_004: %s exit=%d\n%s", producerStarved, code, acsassert.OutputTail(out, 40))
	}
	if passLines(out, producerStarved) != 1 {
		t.Errorf("C2750_004: %s has no PASS line: a run that matched no test is not a proof\n%s", producerStarved, acsassert.OutputTail(out, 20))
	}
}

func TestC2750_005_ClaudeSpanAndItsStarvedReproducerPass20RunsBesideALoadedHost(t *testing.T) {
	pattern := "^(" + claudeSpan + "|" + producerStarved + ")$"
	out, code := goTestBesideLoad(t, "-count="+strconv.Itoa(stressRuns), "-run", pattern, bridgePkg)
	if code != 0 {
		t.Errorf("C2750_005: exit=%d under -count=%d beside a CPU load\n%s", code, stressRuns, acsassert.OutputTail(out, 40))
	}
	for _, name := range []string{claudeSpan, producerStarved} {
		if got := passLines(out, name); got != stressRuns {
			t.Errorf("C2750_005: %s reported %d passes, want %d\n%s", name, got, stressRuns, acsassert.OutputTail(out, 20))
		}
		if strings.Contains(out, "--- FAIL: "+name) {
			t.Errorf("C2750_005: %s has a --- FAIL line in a loaded %d-run stress", name, stressRuns)
		}
	}
}

func TestC2750_006_TheWholeE2EFamilyPassesUnderRaceBesideALoadedHost(t *testing.T) {
	out, code := goTestBesideLoad(t, "-race", "-count=1", "-run", "^TestChannelE2E_RealFixtures_", bridgePkg)
	if code != 0 {
		t.Errorf("C2750_006: the e2e family exit=%d under -race beside a CPU load\n%s", code, acsassert.OutputTail(out, 40))
	}
	for _, name := range []string{claudeSpan, hostLagFamily, producerStarved} {
		if passLines(out, name) != 1 {
			t.Errorf("C2750_006: %s did not pass exactly once: a missing or skipped test is not a proof\n%s", name, acsassert.OutputTail(out, 20))
		}
	}
}

func parseHarness(t *testing.T) map[string]*ast.File {
	t.Helper()
	fset := token.NewFileSet()
	files := map[string]*ast.File{}
	for _, name := range harnessFiles {
		f, err := parser.ParseFile(fset, filepath.Join(acsassert.RepoRoot(t), "go", "internal", "bridge", name), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		files[name] = f
	}
	return files
}

func timeCall(c *ast.CallExpr) (string, bool) {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != "time" {
		return "", false
	}
	return sel.Sel.Name, true
}

func isTimeNowChain(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	name, ok := timeCall(call)
	return ok && name == "Now"
}

func wallClockFindings(files map[string]*ast.File) []string {
	var findings []string
	for file, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if name, ok := timeCall(call); ok {
				switch name {
				case "After", "AfterFunc", "NewTimer", "Tick", "NewTicker", "Since", "Until":
					findings = append(findings, file+": time."+name)
				case "Sleep":
					if len(call.Args) != 1 {
						return true
					}
					id, isIdent := call.Args[0].(*ast.Ident)
					if !isIdent || !injectedLagVars[id.Name] {
						findings = append(findings, file+": time.Sleep with a fixed duration")
					}
				}
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Add" && isTimeNowChain(sel.X) {
				findings = append(findings, file+": time.Now().Add deadline")
			}
			return true
		})
	}
	return findings
}

// acs-predicate: config-check
func TestC2750_007_NoFixedSleepOrWallClockBudgetDecidesTheSpanRecovery(t *testing.T) {
	findings := wallClockFindings(parseHarness(t))
	for _, f := range findings {
		t.Errorf("C2750_007: %s in the claude-span harness: wait on the event the test needs, never on a clock", f)
	}
}

// acs-predicate: config-check
func TestC2750_008_NoBackstopTimeoutInTheHarnessIsRaised(t *testing.T) {
	seen := 0
	for file, f := range parseHarness(t) {
		ast.Inspect(f, func(n ast.Node) bool {
			b, ok := n.(*ast.BinaryExpr)
			if !ok || b.Op != token.MUL {
				return true
			}
			sel, ok := b.Y.(*ast.SelectorExpr)
			lit, isLit := b.X.(*ast.BasicLit)
			if !ok || !isLit || lit.Kind != token.INT || sel.Sel.Name != "Minute" {
				return true
			}
			seen++
			if mins, err := strconv.Atoi(lit.Value); err != nil || mins > maxBackstopMins {
				t.Errorf("C2750_008: %s has a %s-minute budget, above the %d-minute backstop of the original harness: never raise a timeout to hide a race", file, lit.Value, maxBackstopMins)
			}
			return true
		})
	}
	if seen == 0 {
		t.Errorf("C2750_008: the harness has no minute-scale backstop left: a stuck driver would hang the package until the go test timeout")
	}
}

func TestC2750_009_TheHostLagReproducerKeepsItsLagsAndStillPasses(t *testing.T) {
	out, code := goTestBesideLoad(t, "-race", "-count=1", "-run", "^"+hostLagFamily+"$", bridgePkg)
	if code != 0 {
		t.Errorf("C2750_009: %s exit=%d\n%s", hostLagFamily, code, acsassert.OutputTail(out, 40))
	}
	for _, sub := range []string{"slow_to_idle_reached", "slow_after_idle_reached"} {
		if !strings.Contains(out, "--- PASS: "+hostLagFamily+"/"+sub+" (") {
			t.Errorf("C2750_009: subtest %s did not pass: an event-driven wait must survive the injected host lag", sub)
		}
	}
}
