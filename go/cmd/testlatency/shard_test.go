package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/iotest"
)

func TestShard_AddsTheShardFieldAndKeepsThePackage(t *testing.T) {
	t.Parallel()
	events := []string{
		`{"Time":"2026-12-01T00:00:00Z","Action":"run","Package":"example.com/m/cmd/evolve","Test":"TestAlpha"}`,
		`{"Action":"pass","Package":"example.com/m/cmd/evolve","Elapsed":1.5}`,
		`{}`,
	}
	text := "ok  \texample.com/m/cmd/evolve\t1.5s"
	stream := strings.Join(events, "\n") + "\n" + text + "\n\n{broken json\n"
	code, out, errOut := runWith(stream, "-shard", "a-j")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 6 {
		t.Fatalf("output has %d lines, want 6:\n%s", len(lines), out)
	}
	for i, in := range events {
		var got, want map[string]any
		if err := json.Unmarshal([]byte(lines[i]), &got); err != nil {
			t.Fatalf("line %d is not JSON: %q", i, lines[i])
		}
		if err := json.Unmarshal([]byte(in), &want); err != nil {
			t.Fatal(err)
		}
		want["Shard"] = "a-j"
		if len(got) != len(want) {
			t.Errorf("line %d = %v, want %v", i, got, want)
		}
		for key, value := range want {
			if got[key] != value {
				t.Errorf("line %d field %s = %v, want %v", i, key, got[key], value)
			}
		}
	}
	if lines[3] != text || lines[4] != "" || lines[5] != "{broken json" {
		t.Errorf("a line that is not an event must pass unchanged: %q", lines[3:])
	}
}

func TestShard_AnEventThatAlreadyHoldsAShardKeepsOnlyTheNewOne(t *testing.T) {
	t.Parallel()
	_, out, _ := runWith(`{"Action":"pass","Shard":"old","Package":"p"}`+"\n", "-shard", "new")
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil || got["Shard"] != "new" {
		t.Fatalf("output %q, want the shard new, err %v", out, err)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestShard_AWriteOrReadFailureExitsOneAndNamesTheCause(t *testing.T) {
	t.Parallel()
	var errOut bytes.Buffer
	if code := runShard("a-j", strings.NewReader(`{"Action":"pass"}`+"\n"), failingWriter{}, &errOut); code != 1 || !strings.Contains(errOut.String(), "disk full") {
		t.Errorf("a write failure: exit %d stderr %q, want 1 naming the cause", code, errOut.String())
	}
	errOut.Reset()
	if code := runShard("a-j", iotest.ErrReader(errors.New("pipe broke")), &bytes.Buffer{}, &errOut); code != 1 || !strings.Contains(errOut.String(), "pipe broke") {
		t.Errorf("a read failure: exit %d stderr %q, want 1 naming the cause", code, errOut.String())
	}
}

func TestShard_ARefusedNameExitsTwo(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"Bad", "a b", "rest/x"} {
		if code, out, errOut := runWith(`{"Action":"pass"}`+"\n", "-shard", name); code != 2 || out != "" || !strings.Contains(errOut, "-shard") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q, want 2 naming -shard", name, code, out, errOut)
		}
	}
}
