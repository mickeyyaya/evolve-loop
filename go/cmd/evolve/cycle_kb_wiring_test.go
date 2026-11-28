package main

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/research"
)

const cycleKBLesson = "- id: wired-lesson\n  description: \"zephyr failure mode wiring\"\n  confidence: 0.8\n  failureContext:\n    failedStep: audit\n"

func cycleKBProject(t *testing.T, policyJSON string) string {
	t.Helper()
	root := t.TempDir()
	lessons := filepath.Join(root, ".evolve", "instincts", "lessons")
	if err := os.MkdirAll(lessons, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lessons, "wired.yaml"), []byte(cycleKBLesson), 0o644); err != nil {
		t.Fatal(err)
	}
	if policyJSON != "" {
		if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(policyJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func shadowLogLines(t *testing.T, path string) int {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		n++
	}
	return n
}

func TestCycleKB_DefaultsToFileKBAndWritesNoShadowLog(t *testing.T) {
	t.Parallel()
	root := cycleKBProject(t, "")
	var stderr bytes.Buffer

	kb := cycleKB(root, &stderr)

	if _, ok := kb.(*research.FileKB); !ok {
		t.Fatalf("cycleKB with no policy built %T, want *research.FileKB", kb)
	}
	if _, err := kb.Lookup(context.Background(), research.Query{FailureMode: "zephyr"}); err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".evolve", "kb-shadow.ndjson")); !os.IsNotExist(err) {
		t.Errorf("default stage created a shadow log (stat err = %v)", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("default stage wrote to stderr: %s", stderr.String())
	}
}

func TestCycleKB_ShadowStagePlanKeepsFileKBResultAndRecordsBothRankers(t *testing.T) {
	t.Parallel()
	root := cycleKBProject(t, `{"research":{"ranker":"shadow"}}`)
	var stderr bytes.Buffer
	q := research.Query{FailureMode: "zephyr wiring"}

	kb := cycleKB(root, &stderr)
	got, err := kb.Lookup(context.Background(), q)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}

	want, err := research.NewFileKBWithRecall(kbRootsAbs(root), 5).Lookup(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) || len(got) != 1 || got[0].ID != "wired-lesson" {
		t.Errorf("shadow-stage plan result = %+v, want the FileKB result %+v", got, want)
	}
	if n := shadowLogLines(t, filepath.Join(root, ".evolve", "kb-shadow.ndjson")); n != 1 {
		t.Errorf("shadow log has %d lines, want 1", n)
	}
	if stderr.Len() != 0 {
		t.Errorf("healthy shadow stage wrote to stderr: %s", stderr.String())
	}
}

func TestCycleKB_UnknownStageWarnsAndFallsBackToFileKB(t *testing.T) {
	t.Parallel()
	root := cycleKBProject(t, `{"research":{"ranker":"candidate"}}`)
	var stderr bytes.Buffer

	kb := cycleKB(root, &stderr)

	if _, ok := kb.(*research.FileKB); !ok {
		t.Errorf("unknown stage built %T, want the *research.FileKB fallback", kb)
	}
	if stderr.Len() == 0 {
		t.Errorf("unknown stage fell back silently, want a WARN on stderr")
	}
}

func TestCycleKB_ShadowSinkFailureWarnsAndKeepsPlanResult(t *testing.T) {
	t.Parallel()
	root := cycleKBProject(t, `{"research":{"ranker":"shadow"}}`)
	if err := os.MkdirAll(filepath.Join(root, ".evolve", "kb-shadow.ndjson"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	kb := cycleKB(root, &stderr)

	got, err := kb.Lookup(context.Background(), research.Query{FailureMode: "zephyr wiring"})

	if err != nil || len(got) != 1 || got[0].ID != "wired-lesson" {
		t.Fatalf("Lookup = (%+v, %v), want the FileKB result and no error", got, err)
	}
	if stderr.Len() == 0 {
		t.Errorf("a failed shadow write was swallowed, want a WARN on stderr")
	}
}
