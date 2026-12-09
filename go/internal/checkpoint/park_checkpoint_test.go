package checkpoint

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParkCheckpoint_ReenablesTheResumeGrantAtTheLivePhase(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "cycle-state.json")
	raw := `{"cycle_id":3,"phase":"build","checkpoint":{"enabled":false,"reason":"retired","resumeFromPhase":"tdd","gitHead":"abc","scope":["x"]}}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	cp, err := ParkCheckpoint(path, "build", fixedTime())

	if err != nil {
		t.Fatal(err)
	}
	if !cp.Enabled || cp.Reason != ReasonOperatorRequest || cp.ResumeFromPhase != "build" || cp.GitHead != "abc" || len(cp.Scope) != 1 {
		t.Errorf("checkpoint = %+v, want enabled operator-requested at build with base and scope kept", cp)
	}
	if _, err := ParkCheckpoint(filepath.Join(t.TempDir(), "none.json"), "build", fixedTime()); err == nil {
		t.Error("ParkCheckpoint of a missing state = nil error")
	}
}
