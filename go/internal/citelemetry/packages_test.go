package citelemetry

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const shardedStream = `{"Time":"2026-10-20T10:11:10Z","Action":"start","Package":"example.com/m/go/cmd/x","Shard":"a-j"}
{"Time":"2026-10-20T10:11:20Z","Action":"pass","Package":"example.com/m/go/cmd/x","Shard":"a-j","Test":"TestAlpha","Elapsed":30}
{"Time":"2026-10-20T10:12:20Z","Action":"pass","Package":"example.com/m/go/cmd/x","Shard":"a-j","Elapsed":70}
{"Time":"2026-10-20T10:12:25Z","Action":"start","Package":"example.com/m/go/cmd/x","Shard":"rest"}
{"Time":"2026-10-20T10:12:30Z","Action":"pass","Package":"example.com/m/go/cmd/x","Shard":"rest","Test":"TestZulu","Elapsed":5}
{"Time":"2026-10-20T10:12:31Z","Action":"pass","Package":"example.com/m/go/cmd/x","Shard":"rest","Test":"TestYankee","Elapsed":6}
{"Time":"2026-10-20T10:14:25Z","Action":"pass","Package":"example.com/m/go/cmd/x","Shard":"rest","Elapsed":120}
`

func parseShardedEvents(t *testing.T) []event {
	t.Helper()
	events, err := decodeLines[event]([]byte(shardedStream))
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func TestCollectPackages_KeepsEachShardOfAPackageApart(t *testing.T) {
	t.Parallel()
	runs := collectPackages(parseShardedEvents(t))
	if len(runs) != 2 {
		t.Fatalf("runs = %d, want one for each label", len(runs))
	}
	first, second := runs[0], runs[1]
	if first.shard != "a-j" || first.wall != 70 || len(first.tests) != 1 || first.label() != "example.com/m/go/cmd/x shard a-j" {
		t.Errorf("first label = %+v", first)
	}
	if second.shard != "rest" || second.wall != 120 || len(second.tests) != 2 || second.label() != "example.com/m/go/cmd/x shard rest" {
		t.Errorf("second label = %+v", second)
	}
	if want := time.Date(2026, 10, 20, 10, 12, 25, 0, time.UTC); !second.start.Equal(want) {
		t.Errorf("second label starts %v, want %v", second.start, want)
	}
	if (&packageRun{name: "p"}).label() != "p" {
		t.Error("an unsharded package keeps its import path as its label")
	}
}

func TestRun_AHungShardIsNamedByItsLabelInIncomplete(t *testing.T) {
	t.Parallel()
	hung := `{"Time":"2026-10-20T10:11:10Z","Action":"start","Package":"example.com/m/go/cmd/x","Shard":"rest"}` + "\n"
	jobs := writeDir(t, map[string]string{"jobs.json": jobsJSON})
	art := writeDir(t, map[string]string{testJSONFile: hung, rusageFile: rusage, samplesFile: samples})
	rep, err := Run(filepath.Join(jobs, "jobs.json"), []string{"macOS job=" + art})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Incomplete) != 1 || rep.Incomplete[0] != "example.com/m/go/cmd/x shard rest" {
		t.Fatalf("Incomplete = %v, want the shard label", rep.Incomplete)
	}
}

func TestRun_AShardedPackageGivesOneRowForEachLabelWithUnknownRusage(t *testing.T) {
	t.Parallel()
	jobs := writeDir(t, map[string]string{"jobs.json": jobsJSON})
	art := writeDir(t, map[string]string{testJSONFile: shardedStream, rusageFile: rusage, samplesFile: samples})
	rep, err := Run(filepath.Join(jobs, "jobs.json"), []string{"macOS job=" + art})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Packages) != 2 || rep.Packages[0].Package != mod+"cmd/x shard rest" || rep.Packages[1].Package != mod+"cmd/x shard a-j" {
		t.Fatalf("packages = %+v", rep.Packages)
	}
	for _, p := range rep.Packages {
		if p.Rusage != nil || p.Limit != "unknown" {
			t.Errorf("%s: rusage %+v limit %q, want none and unknown", p.Package, p.Rusage, p.Limit)
		}
	}
	if len(rep.CriticalPath) < 3 || !strings.HasSuffix(rep.CriticalPath[2].Unit, "shard rest") {
		t.Errorf("the critical path names the slowest label: %+v", rep.CriticalPath)
	}
}
