package manifests

import "testing"

func TestAPICoverNamed(t *testing.T) {
	if _, err := FS.ReadFile("claude-tmux.json"); err != nil {
		t.Fatal(err)
	}
	if len(Binaries()) == 0 || len(InteractiveDrivers()) == 0 || TmuxSuffix == "" {
		t.Fatal("manifest tables are empty")
	}
}
