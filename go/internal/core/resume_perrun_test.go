package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPerRunCheckpointResumable(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write := func(name, reason string, enabled bool) string {
		t.Helper()
		p := filepath.Join(dir, name+".json")
		body := fmt.Sprintf(`{"cycle_id":7,"phase":"tdd","checkpoint":{"enabled":%t,"reason":%q,"resumeFromPhase":"tdd"}}`, enabled, reason)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, reason := range ResumableReasons() {
		rp, err := PerRunCheckpointResumable(write(reason, reason, true), dir, ResumeOptions{})
		if err != nil || rp == nil || rp.Reason != reason {
			t.Errorf("reason %q: rp = %+v err = %v; want it resumable", reason, rp, err)
		}
	}
	if IsResumableReason("phase-complete") {
		t.Fatal("the fixture reason phase-complete became resumable")
	}
	cases := []struct {
		name, reason string
		enabled      bool
	}{
		{"a reason loop --resume skips", "phase-complete", true},
		{"an empty reason", "", true},
		{"a disabled checkpoint", "quota-likely", false},
	}
	for _, tc := range cases {
		rp, err := PerRunCheckpointResumable(write(tc.name, tc.reason, tc.enabled), dir, ResumeOptions{})
		if !errors.Is(err, ErrNoCheckpoint) || rp != nil {
			t.Errorf("%s: rp = %+v err = %v; want ErrNoCheckpoint", tc.name, rp, err)
		}
	}
	if _, err := PerRunCheckpointResumable(filepath.Join(dir, "absent.json"), dir, ResumeOptions{}); !errors.Is(err, ErrNoCheckpoint) {
		t.Errorf("an absent state: err = %v; want ErrNoCheckpoint", err)
	}
}
