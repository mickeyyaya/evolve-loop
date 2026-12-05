package citelemetry

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestAmplified_ManySpawnLinesAreAllCounted(t *testing.T) {
	t.Parallel()
	line := "{\"package\":\"cmd/x\",\"tool\":\"git\"}\n"
	rep := runWithSpawns(t, map[string]string{testJSONFile: stream, spawnsFile: strings.Repeat(line, 1000)})
	if s := rep.Packages[0].Spawns; s == nil || *s != (SpawnCounts{Git: 1000}) {
		t.Fatalf("spawns = %+v, want 1000 git", s)
	}
}

func TestAmplified_OtherToolsOnlyCountAsZero(t *testing.T) {
	t.Parallel()
	rep := runWithSpawns(t, map[string]string{testJSONFile: stream, spawnsFile: "{\"package\":\"cmd/x\",\"tool\":\"make\"}\n{\"package\":\"cmd/x\",\"tool\":\"\"}\n"})
	if s := rep.Packages[0].Spawns; s == nil || *s != (SpawnCounts{}) {
		t.Fatalf("spawns = %+v, want zero counts", s)
	}
}

func TestAmplified_ErrorNamesTheLineOfTheBadRecord(t *testing.T) {
	t.Parallel()
	jobs := writeDir(t, map[string]string{"jobs.json": jobsJSON})
	dir := writeDir(t, map[string]string{testJSONFile: stream, spawnsFile: "{\"package\":\"cmd/x\",\"tool\":\"git\"}\n{\"package\":\"cmd/x\",\"tool\":\"go\"}\n[1]\n"})
	_, err := Run(filepath.Join(jobs, "jobs.json"), []string{"macOS job=" + dir})
	var le *LineError
	if !errors.As(err, &le) || le.Line != 3 {
		t.Fatalf("err = %v, want a LineError at line 3", err)
	}
}
