package citelemetry

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCountSpawns_CountsGitAndGoPerPackageAndIgnoresOtherTools(t *testing.T) {
	records, err := decodeSpawns([]byte("{\"package\":\"cmd/x\",\"tool\":\"git\"}\n\n{\"package\":\"cmd/x\",\"tool\":\"go\"}\n{\"package\":\"cmd/x\",\"tool\":\"make\"}\n{\"package\":\"internal/y\",\"tool\":\"git\"}\n"))
	if err != nil {
		t.Fatal(err)
	}
	counts := countSpawns(records)
	var x SpawnCounts = *counts["cmd/x"]
	if x.Git != 1 || x.Go != 1 || counts["internal/y"].Git != 1 || counts["internal/y"].Go != 0 {
		t.Errorf("counts = %+v %+v", x, counts["internal/y"])
	}
}

func TestDecodeSpawns_ReportsTheLineOfAPackagelessRecord(t *testing.T) {
	_, err := decodeSpawns([]byte("{\"package\":\"a\"}\n{\"tool\":\"git\"}\n"))
	var le *LineError
	if !errors.As(err, &le) || le.Line != 2 || !errors.Is(err, errNoSpawnPackage) {
		t.Errorf("err = %v", err)
	}
}

func TestSpawnCountsCells_AbsentRendersDashes(t *testing.T) {
	var absent *SpawnCounts
	if g, o := absent.cells(); g != "-" || o != "-" {
		t.Errorf("cells = %s %s", g, o)
	}
	if g, o := (&SpawnCounts{Git: 3, Go: 1}).cells(); g != "3" || o != "1" {
		t.Errorf("cells = %s %s", g, o)
	}
}

func runWithSpawns(t *testing.T, files map[string]string) Report {
	t.Helper()
	jobs := writeDir(t, map[string]string{"jobs.json": jobsJSON})
	art := writeDir(t, files)
	rep, err := Run(filepath.Join(jobs, "jobs.json"), []string{"macOS job=" + art})
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestRun_AttachesSpawnCountsByPackageWithoutRusage(t *testing.T) {
	t.Parallel()
	spawned := runWithSpawns(t, map[string]string{testJSONFile: stream, spawnsFile: "{\"package\":\"cmd/x\",\"tool\":\"git\"}\n{\"package\":\"cmd/x\",\"tool\":\"go\"}\n"})
	if len(spawned.Packages) == 0 || spawned.Packages[0].Spawns == nil || *spawned.Packages[0].Spawns != (SpawnCounts{Git: 1, Go: 1}) {
		t.Fatalf("packages = %+v", spawned.Packages)
	}
	elsewhere := runWithSpawns(t, map[string]string{testJSONFile: stream, spawnsFile: "{\"package\":\"cmd/other\",\"tool\":\"git\"}\n"})
	if s := elsewhere.Packages[0].Spawns; s == nil || *s != (SpawnCounts{}) {
		t.Errorf("a package without spawn lines = %+v, want zero counts", s)
	}
	absent := runWithSpawns(t, map[string]string{testJSONFile: stream})
	if absent.Packages[0].Spawns != nil {
		t.Errorf("no spawns file = %+v, want absent", absent.Packages[0].Spawns)
	}
	sharded := runWithSpawns(t, map[string]string{testJSONFile: shardedStream, spawnsFile: ""})
	for _, p := range sharded.Packages {
		if p.Spawns != nil {
			t.Errorf("%s: shard row has spawns %+v, want absent", p.Package, p.Spawns)
		}
	}
}

func TestRun_FailsLoudlyOnABadSpawnsFile(t *testing.T) {
	t.Parallel()
	jobs := writeDir(t, map[string]string{"jobs.json": jobsJSON})
	malformed := writeDir(t, map[string]string{testJSONFile: stream, spawnsFile: "{bad"})
	unreadable := writeDir(t, map[string]string{testJSONFile: stream})
	if err := os.Mkdir(filepath.Join(unreadable, spawnsFile), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{malformed, unreadable} {
		if rep, err := Run(filepath.Join(jobs, "jobs.json"), []string{"macOS job=" + dir}); err == nil {
			t.Errorf("%s: no error, report %+v", dir, rep)
		}
	}
}
