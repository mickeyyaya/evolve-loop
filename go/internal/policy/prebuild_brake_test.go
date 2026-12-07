package policy

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPrebuildBrake_DefaultsAndOverrides(t *testing.T) {
	t.Parallel()
	var wantDefault PrebuildBrakeConfig = DefaultPrebuildBrakeConfig()
	if wantDefault != (PrebuildBrakeConfig{Items: 3, WindowCycles: 15}) {
		t.Fatalf("DefaultPrebuildBrakeConfig = %+v, want {Items:3 WindowCycles:15}", wantDefault)
	}
	cases := map[string]struct {
		p    Policy
		want PrebuildBrakeConfig
	}{
		"empty":           {Policy{}, PrebuildBrakeConfig{Items: 3, WindowCycles: 15}},
		"items only":      {Policy{PrebuildBrakeItems: 5}, PrebuildBrakeConfig{Items: 5, WindowCycles: 15}},
		"window only":     {Policy{PrebuildBrakeWindowCycles: 8}, PrebuildBrakeConfig{Items: 3, WindowCycles: 8}},
		"both overridden": {Policy{PrebuildBrakeItems: 2, PrebuildBrakeWindowCycles: 6}, PrebuildBrakeConfig{Items: 2, WindowCycles: 6}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := tc.p.PrebuildBrakeConfig(); got != tc.want {
				t.Errorf("PrebuildBrakeConfig = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestPrebuildBrake_LoadAndRejectsNegative(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"prebuild_brake_items":2,"prebuild_brake_window_cycles":7}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := p.PrebuildBrakeConfig(); got != (PrebuildBrakeConfig{Items: 2, WindowCycles: 7}) {
		t.Errorf("PrebuildBrakeConfig = %+v, want {Items:2 WindowCycles:7}", got)
	}
	for _, raw := range []string{
		`{"prebuild_brake_items":-1}`,
		`{"prebuild_brake_window_cycles":-2}`,
	} {
		if _, err := Parse([]byte(raw)); !errors.Is(err, ErrNegativePrebuildBrake) {
			t.Errorf("Parse(%s) = %v, want %v", raw, err, ErrNegativePrebuildBrake)
		}
	}
}
