package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
)

func TestExperimentStampFromWorkspace_ReadsTheArmsAndTheHashOfTheRunRecord(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	body := `{"cycle_id":3,"experiments":[{"experiment":"e","arm":"a"}],"config_hash":"h1","harness_version":"hv1"}`
	if err := os.WriteFile(filepath.Join(ws, RunStateFile), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	want := ExperimentStamp{Arms: []cyclestate.ExperimentArm{{Experiment: "e", Arm: "a"}}, ConfigHash: "h1", HarnessVersion: "hv1"}
	if got := ExperimentStampFromWorkspace(ws); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestExperimentStampFromWorkspace_AWorkspaceWithNoUsableRecordGivesNothing(t *testing.T) {
	t.Parallel()
	malformed := t.TempDir()
	if err := os.WriteFile(filepath.Join(malformed, RunStateFile), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	unreadable := t.TempDir()
	if err := os.Mkdir(filepath.Join(unreadable, RunStateFile), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, ws := range map[string]string{"empty path": "", "no file": t.TempDir(), "malformed": malformed, "unreadable": unreadable} {
		if got := ExperimentStampFromWorkspace(ws); !reflect.DeepEqual(got, ExperimentStamp{}) {
			t.Fatalf("%s: got %+v, want nothing", name, got)
		}
	}
}
