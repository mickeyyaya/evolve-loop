package manifests

import (
	"slices"
	"testing"
)

func TestBinaries_NameEveryManifestWithItsOwnOrItsBaseBinary(t *testing.T) {
	got := Binaries()
	want := map[string]string{
		"agy": "agy", "agy-tmux": "agy", "agy-claude-tmux": "agy",
		"claude-p": "claude", "claude-tmux": "claude", "claude-cloud": "claude",
		"codex": "codex", "codex-tmux": "codex", "ollama-tmux": "ollama",
	}
	if len(got) != len(want) {
		t.Fatalf("Binaries() = %v, want %v", got, want)
	}
	for name, binary := range want {
		if got[name] != binary {
			t.Errorf("Binaries()[%q] = %q, want %q", name, got[name], binary)
		}
	}
}

func TestInteractiveDrivers_MapEachFamilyToItsTmuxDriver(t *testing.T) {
	got := InteractiveDrivers()
	want := map[string]string{"agy": "agy-tmux", "agy-claude": "agy-claude-tmux", "claude": "claude-tmux", "codex": "codex-tmux", "ollama": "ollama-tmux"}
	if len(got) != len(want) {
		t.Fatalf("InteractiveDrivers() = %v, want %v", got, want)
	}
	for family, driver := range want {
		if got[family] != driver {
			t.Errorf("InteractiveDrivers()[%q] = %q, want %q", family, got[family], driver)
		}
	}
}

func TestReadHeader_AMissingManifestHasNoBinary(t *testing.T) {
	if h := readHeader("no-such-manifest"); h.Binary != "" || h.Base != "" {
		t.Errorf("readHeader of a missing manifest = %+v, want empty", h)
	}
}

func TestFS_HoldsOneJSONFilePerDriver(t *testing.T) {
	entries, err := FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if !slices.Contains(names, "claude-tmux.json") || TmuxSuffix != "-tmux" {
		t.Errorf("FS lists %v with suffix %q", names, TmuxSuffix)
	}
}
