package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge/channel"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/reader"
	"github.com/mickeyyaya/evolve-loop/go/internal/events/wake"
)

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestRenderFeedLine_Correlation(t *testing.T) {
	t.Parallel()
	e := map[string]any{
		"kind": "correlation",
		"data": map[string]any{"sub": "request", "corr_id": "c1"},
	}
	got := renderFeedLine(e)
	if !strings.Contains(got, "correlation") || !strings.Contains(got, "request") || !strings.Contains(got, "c1") {
		t.Fatalf("render = %q; want to contain 'correlation', 'request', 'c1'", got)
	}
	if !strings.Contains(got, "corr_id=c1") {
		t.Fatalf("render = %q; want corr_id=c1", got)
	}
}

func TestRenderFeedLine_CorrelationMissingData(t *testing.T) {
	t.Parallel()
	e := map[string]any{"kind": "correlation"}
	got := renderFeedLine(e)
	if !strings.Contains(got, "correlation") {
		t.Fatalf("render = %q; want 'correlation'", got)
	}
}

func TestRenderFeedLine_CorrelationWrongDataType(t *testing.T) {
	t.Parallel()
	e := map[string]any{"kind": "correlation", "data": "not-a-map"}
	got := renderFeedLine(e)
	if !strings.Contains(got, "correlation") {
		t.Fatalf("render = %q; want 'correlation'", got)
	}
}

func TestRenderFeedLine_AssistantText(t *testing.T) {
	t.Parallel()
	e := map[string]any{
		"seq":  float64(1),
		"kind": "assistant_text",
		"data": map[string]any{"text": "hello world"},
	}
	got := renderFeedLine(e)
	if !strings.Contains(got, "assistant_text") || !strings.Contains(got, "hello") {
		t.Fatalf("render = %q; want assistant_text and 'hello'", got)
	}
	if !strings.Contains(got, "seq=1") {
		t.Fatalf("render = %q; want seq=1", got)
	}
}

func TestRenderFeedLine_AssistantTextTruncation(t *testing.T) {
	t.Parallel()
	longText := strings.Repeat("x", 200)
	e := map[string]any{
		"kind": "assistant_text",
		"data": map[string]any{"text": longText},
	}
	got := renderFeedLine(e)
	if len(got) > 200 {
		t.Fatalf("render not truncated: len=%d, got=%q", len(got), got[:50])
	}
}

func TestRenderFeedLine_NoData(t *testing.T) {
	t.Parallel()
	e := map[string]any{"kind": "tool_use"}
	got := renderFeedLine(e)
	if !strings.Contains(got, "tool_use") {
		t.Fatalf("render = %q; want 'tool_use'", got)
	}
}

func TestRenderFeedLine_SeqPresent(t *testing.T) {
	t.Parallel()
	e := map[string]any{"seq": float64(42), "kind": "ping"}
	got := renderFeedLine(e)
	if !strings.Contains(got, "seq=42") {
		t.Fatalf("render = %q; want seq=42", got)
	}
}

func TestRunBridgeWatchOnce_RendersFeed(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	feedContent := `{"seq":1,"kind":"assistant_text","data":{"text":"hello"}}` + "\n" +
		`{"seq":2,"kind":"correlation","data":{"sub":"request","corr_id":"c1","at_seq":2}}` + "\n"
	if err := os.WriteFile(channel.FeedPath(ws, "build"), []byte(feedContent), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	var out bytes.Buffer
	if err := runBridgeWatchOnce(&out, ws, "build"); err != nil {
		t.Fatalf("watch: %v", err)
	}
	s := out.String()
	if !strings.Contains(s, "assistant_text") || !strings.Contains(s, "hello") {
		t.Fatalf("missing assistant_text/hello in:\n%s", s)
	}
	if !strings.Contains(s, "request") || !strings.Contains(s, "corr_id=c1") {
		t.Fatalf("missing 'request corr_id=c1' in:\n%s", s)
	}
}

func TestRunBridgeWatchOnce_MissingFeedNoError(t *testing.T) {
	t.Parallel()
	if err := runBridgeWatchOnce(&bytes.Buffer{}, t.TempDir(), "build"); err != nil {
		t.Fatalf("missing feed should return nil err, got %v", err)
	}
}

func TestRunBridgeWatchOnce_MalformedLinesSkipped(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	feedContent := "not-json\n" +
		`{"seq":1,"kind":"ping"}` + "\n" +
		"{broken\n"
	if err := os.WriteFile(channel.FeedPath(ws, "agent"), []byte(feedContent), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	var out bytes.Buffer
	if err := runBridgeWatchOnce(&out, ws, "agent"); err != nil {
		t.Fatalf("malformed lines should not error: %v", err)
	}
	s := out.String()
	if !strings.Contains(s, "ping") {
		t.Fatalf("valid line 'ping' missing in:\n%s", s)
	}
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 rendered line, got %d:\n%s", len(lines), s)
	}
}

func TestRunBridgeWatchOnce_EmptyFeedNoOutput(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	if err := os.WriteFile(channel.FeedPath(ws, "scout"), []byte(""), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	var out bytes.Buffer
	if err := runBridgeWatchOnce(&out, ws, "scout"); err != nil {
		t.Fatalf("empty feed: %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("empty feed should produce no output, got %q", out.String())
	}
}

func TestRunBridgeWatchOnce_ReadError(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	feedPath := channel.FeedPath(ws, "build")
	if err := os.MkdirAll(feedPath, 0o755); err != nil {
		t.Fatalf("setup: %v", err)
	}
	err := runBridgeWatchOnce(&bytes.Buffer{}, ws, "build")
	if err == nil {
		t.Fatal("expected error when feed path is a directory, got nil")
	}
}

func TestRenderFeedLine_SeqIntType(t *testing.T) {
	t.Parallel()
	e := map[string]any{"seq": 7, "kind": "ping"}
	got := renderFeedLine(e)
	if !strings.Contains(got, "seq=7") {
		t.Fatalf("render = %q; want seq=7", got)
	}
}

func TestRunBridge_Watch_FeedReadError(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	feedPath := channel.FeedPath(ws, "build")
	if err := os.MkdirAll(feedPath, 0o755); err != nil {
		t.Fatalf("setup: %v", err)
	}
	var out, errb bytes.Buffer
	code := runBridge([]string{"watch", "--workspace=" + ws, "--agent=build"}, nil, &out, &errb)
	if code != 1 {
		t.Fatalf("expected exit 1 on feed read error, got %d; stderr=%q", code, errb.String())
	}
}

func TestRunBridge_Watch_MissingWorkspace(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	code := runBridge([]string{"watch", "--agent=build"}, nil, &out, &errb)
	if code != 10 {
		t.Fatalf("missing --workspace: exit=%d, want 10; stderr=%q", code, errb.String())
	}
	if !strings.Contains(errb.String(), "workspace") {
		t.Errorf("stderr should mention workspace; got %q", errb.String())
	}
}

func TestRunBridge_Watch_MissingAgent(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	code := runBridge([]string{"watch", "--workspace=/tmp/x"}, nil, &out, &errb)
	if code != 10 {
		t.Fatalf("missing --agent: exit=%d, want 10; stderr=%q", code, errb.String())
	}
	if !strings.Contains(errb.String(), "agent") {
		t.Errorf("stderr should mention agent; got %q", errb.String())
	}
}

func TestRunBridge_Watch_NoFollowRendersAndReturns(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	feedContent := `{"seq":1,"kind":"ping","data":{}}` + "\n"
	if err := os.WriteFile(channel.FeedPath(ws, "build"), []byte(feedContent), 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}
	var out, errb bytes.Buffer
	code := runBridge([]string{"watch", "--workspace=" + ws, "--agent=build"}, nil, &out, &errb)
	if code != 0 {
		t.Fatalf("watch exit=%d, want 0; stderr=%q", code, errb.String())
	}
	if !strings.Contains(out.String(), "ping") {
		t.Fatalf("output missing 'ping': %q", out.String())
	}
}

func TestRunBridge_Watch_HelpFlag(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	code := runBridge([]string{"watch", "--help"}, nil, &out, &errb)
	if code != 0 {
		t.Fatalf("--help exit=%d, want 0", code)
	}
	if !strings.Contains(out.String(), "workspace") {
		t.Errorf("help should mention workspace; got %q", out.String())
	}
}

func TestRunBridge_Watch_UnknownFlag(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer
	code := runBridge([]string{"watch", "--workspace=/tmp/x", "--agent=b", "--bogus=x"}, nil, &out, &errb)
	if code != 10 {
		t.Fatalf("unknown flag: exit=%d, want 10", code)
	}
}

func TestRenderFeedLine_MissingKind(t *testing.T) {
	t.Parallel()
	if got := renderFeedLine(map[string]any{}); !strings.Contains(got, "unknown") {
		t.Fatalf("render = %q; want 'unknown'", got)
	}
}

func cancelStep(cancel context.CancelFunc) (wake.Wake, error) {
	cancel()
	return wake.Wake{}, context.Canceled
}

func changedStep(context.CancelFunc) (wake.Wake, error) { return wake.Wake{Changed: true}, nil }

func appendThenChanged(t *testing.T, path string, text string) func(context.CancelFunc) (wake.Wake, error) {
	return func(context.CancelFunc) (wake.Wake, error) {
		appendFeed(t, path, text)
		return wake.Wake{Changed: true}, nil
	}
}

func TestRunBridgeWatchFollow_CancelledCtxExits(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	appendFeed(t, channel.FeedPath(ws, "scout"), `{"seq":3,"kind":"tick_event"}`)
	w := &feedWaiter{steps: []func(context.CancelFunc) (wake.Wake, error){cancelStep}}

	rc, stdout, _ := followOverFeed(t, ws, w)

	if rc != 0 || stdout != "" {
		t.Fatalf("exit=%d stdout=%q, want 0 and nothing printed", rc, stdout)
	}
}

func TestRunBridgeWatchFollow_TailsNewLines(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	feed := channel.FeedPath(ws, "scout")
	appendFeed(t, feed, `{"seq":1,"kind":"assistant_text","data":{"text":"first"}}`)
	w := &feedWaiter{steps: []func(context.CancelFunc) (wake.Wake, error){
		appendThenChanged(t, feed, `{"seq":2,"kind":"assistant_text","data":{"text":"second"}}`),
		cancelStep,
	}}

	rc, stdout, _ := followOverFeed(t, ws, w)

	if rc != 0 || stdout != "seq=2 assistant_text second\n" {
		t.Fatalf("exit=%d stdout=%q, want only the line appended after the arm", rc, stdout)
	}
}

func TestRunBridgeWatchFollow_NoGrowthNoOutput(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	appendFeed(t, channel.FeedPath(ws, "scout"), `{"seq":1,"kind":"ping"}`)
	w := &feedWaiter{steps: []func(context.CancelFunc) (wake.Wake, error){changedStep, cancelStep}}

	rc, stdout, _ := followOverFeed(t, ws, w)

	if rc != 0 || stdout != "" {
		t.Fatalf("exit=%d stdout=%q, want 0 and no output for a feed that does not grow", rc, stdout)
	}
}

func TestRunBridgeWatchFollow_MissingFeedContinues(t *testing.T) {
	t.Parallel()
	w := &feedWaiter{steps: []func(context.CancelFunc) (wake.Wake, error){changedStep, cancelStep}}

	rc, stdout, stderr := followOverFeed(t, t.TempDir(), w)

	if rc != 0 || stdout != "" || stderr != "" {
		t.Fatalf("exit=%d stdout=%q stderr=%q, want 0 (a missing feed is not fatal)", rc, stdout, stderr)
	}
}

func TestRunBridgeWatchFollow_SkipsMalformedAndEmptyLines(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	feed := channel.FeedPath(ws, "scout")
	appendFeed(t, feed, "")
	w := &feedWaiter{steps: []func(context.CancelFunc) (wake.Wake, error){
		appendThenChanged(t, feed, "\nnot-json\n"+`{"seq":5,"kind":"ping"}`),
		cancelStep,
	}}

	rc, stdout, _ := followOverFeed(t, ws, w)

	if rc != 0 || stdout != "seq=5 ping\n" {
		t.Fatalf("exit=%d stdout=%q, want only the well-formed line", rc, stdout)
	}
}

func TestRunBridgeWatchFollow_AFeedThatCannotBeReadExitsTwo(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	if err := os.Mkdir(channel.FeedPath(ws, "scout"), 0o755); err != nil {
		t.Fatal(err)
	}
	w := &feedWaiter{}

	rc, stdout, stderr := followOverFeed(t, ws, w)

	if rc != exitIO || stdout != "" || !strings.Contains(stderr, "evolve bridge watch:") {
		t.Fatalf("rc=%d stdout=%q stderr=%q, want exit %d naming the command", rc, stdout, stderr, exitIO)
	}
}

func TestBridgeWatchWith_FollowReachesTheFollowThroughTheGivenWaiter(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	w := &feedWaiter{t: t, steps: []func(context.CancelFunc) (wake.Wake, error){
		func(context.CancelFunc) (wake.Wake, error) { return wake.Wake{}, errors.New("kernel gone") },
	}}
	var out, errb bytes.Buffer

	code := bridgeWatchWith(func(*os.File) (reader.Waiter, error) { return w, nil }, []string{"--workspace=" + ws, "--agent=scout", "--follow"}, &out, &errb)

	if code != exitIO || !strings.Contains(errb.String(), "kernel gone") || len(w.armed) != 1 {
		t.Fatalf("exit=%d stderr=%q armed=%d, want the follow to arm once and report the wait failure", code, errb.String(), len(w.armed))
	}
}

func TestBridgeWatchWith_AWaiterThatCannotBeOpenedExitsTwo(t *testing.T) {
	t.Parallel()
	var out, errb bytes.Buffer

	code := bridgeWatchWith(func(*os.File) (reader.Waiter, error) { return nil, wake.ErrRefused }, []string{"--workspace=" + t.TempDir(), "--agent=scout", "--follow"}, &out, &errb)

	if code != exitIO || !strings.Contains(errb.String(), "evolve bridge watch:") {
		t.Fatalf("exit=%d stderr=%q, want exit %d naming the command", code, errb.String(), exitIO)
	}
}

func TestCmdBridgeWatch_FollowFlagParsed(t *testing.T) {
	ws := t.TempDir()
	go func() {
		time.Sleep(60 * time.Millisecond)
		syscall.Kill(syscall.Getpid(), syscall.SIGINT) //nolint:errcheck
	}()
	var out, errb bytes.Buffer
	code := cmdBridgeWatch([]string{"--workspace=" + ws, "--agent=scout", "--follow"}, &out, &errb)
	if code != 0 {
		t.Fatalf("exit=%d want 0 after SIGINT", code)
	}
}
