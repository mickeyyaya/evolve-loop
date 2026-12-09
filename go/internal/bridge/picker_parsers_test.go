package bridge

import (
	"encoding/json"
	"errors"
	"testing"
)

func pickerSet(t *testing.T, manifests map[string]string, broken ...string) DriverSet {
	t.Helper()
	names := make([]string, 0, len(manifests))
	for name := range manifests {
		names = append(names, name)
	}
	return NewDriverSet(names, func(name string) (Manifest, error) {
		for _, b := range broken {
			if b == name {
				return Manifest{}, errManifestBroken
			}
		}
		var m Manifest
		return m, json.Unmarshal([]byte(manifests[name]), &m)
	})
}

var errManifestBroken = errors.New("manifest does not load")

func TestPickerParsers_OnlyAKnownPickerIDGetsAParser(t *testing.T) {
	t.Parallel()
	set := pickerSet(t, map[string]string{
		"a-tmux": `{"parsers":{"picker":"codex-picker-v1"}}`,
		"b-tmux": `{"parsers":{"picker":"no-such-picker-v9"}}`,
		"c-tmux": `{}`,
		"d-tmux": `{"parsers":{"picker":"claude-picker-v1"}}`,
	}, "d-tmux")
	got := PickerParsers(set)
	if len(got) != 1 || got["a"] == nil {
		t.Errorf("PickerParsers = %v, want only family a", got)
	}
}

func TestEffortListers_OnlyAKnownEffortIDGetsALister(t *testing.T) {
	t.Parallel()
	set := pickerSet(t, map[string]string{
		"a-tmux": `{"parsers":{"effort":"help-effort-v1"}}`,
		"b-tmux": `{"parsers":{"effort":"no-such-effort-v9"}}`,
		"c-tmux": `{"parsers":{"effort":"help-effort-v1"}}`,
	}, "c-tmux")
	got := EffortListers(set)
	if len(got) != 1 || got["a"] == nil {
		t.Errorf("EffortListers = %v, want only family a", got)
	}
}

func TestShippedManifests_DeclarePickerAndEffortFormatsForTheirFamilies(t *testing.T) {
	t.Parallel()
	pickers, efforts := PickerParsers(DefaultDriverSet()), EffortListers(DefaultDriverSet())
	for _, family := range []string{"claude", "codex", "agy"} {
		if pickers[family] == nil {
			t.Errorf("no picker parser for %s", family)
		}
	}
	for _, family := range []string{"claude", "agy"} {
		if efforts[family] == nil {
			t.Errorf("no effort lister for %s", family)
		}
	}
	for _, family := range []string{"ollama", "agy-claude"} {
		if pickers[family] != nil || efforts[family] != nil {
			t.Errorf("%s declares no picker or effort format yet has one", family)
		}
	}
	if efforts["codex"] != nil {
		t.Error("codex --help omits reasoning effort; it must not use help discovery")
	}
}

func TestParserKinds_PickerAndEffortAreKnownManifestKinds(t *testing.T) {
	t.Parallel()
	m := Manifest{CLI: "x-tmux", Binary: "x", Parsers: map[string]string{ParserPicker: "claude-picker-v1", ParserEffort: "help-effort-v1"}}
	if err := validateFormats("x-tmux", m); err != nil {
		t.Errorf("a manifest naming known picker and effort ids failed validation: %v", err)
	}
	m.Parsers[ParserPicker] = "no-such-picker-v9"
	if err := validateFormats("x-tmux", m); err == nil {
		t.Error("an unknown picker id passed validation")
	}
}
