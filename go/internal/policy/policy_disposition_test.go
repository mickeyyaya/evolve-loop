package policy

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFailureDispositionConfig_DefaultsAndOverride(t *testing.T) {
	t.Parallel()
	def := Policy{}.FailureDispositionConfig()
	if def.Stage != "shadow" || def.Threshold != 2 {
		t.Fatalf("defaults = %+v, want {shadow 2}", def)
	}
	if def.Enforce() {
		t.Fatal("the shadow default must not enforce")
	}

	proj := Policy{Chronicle: &ChroniclePolicy{Escalation: "enforce"}}.FailureDispositionConfig()
	if !proj.Enforce() {
		t.Fatalf("chronicle.escalation=enforce did not project: %+v", proj)
	}

	over := Policy{
		Chronicle:          &ChroniclePolicy{Escalation: "enforce"},
		FailureDisposition: &FailureDispositionPolicy{Stage: "shadow", Threshold: 5},
	}.FailureDispositionConfig()
	if over.Enforce() || over.Threshold != 5 {
		t.Fatalf("override = %+v, want stage shadow, threshold 5", over)
	}

	full := Policy{FailureDisposition: &FailureDispositionPolicy{Stage: "enforce", Threshold: 3}}.FailureDispositionConfig()
	if !full.Enforce() || full.Threshold != 3 {
		t.Fatalf("full override = %+v", full)
	}
}

func TestFailureDispositionConfig_UnknownStageIsReportOnly(t *testing.T) {
	t.Parallel()
	c := Policy{FailureDisposition: &FailureDispositionPolicy{Stage: "banana"}}.FailureDispositionConfig()
	if c.Enforce() {
		t.Fatal("an unknown stage must be report-only")
	}
}

func TestFailureDispositionConfig_NegativeOverridesResolveToDefaults(t *testing.T) {
	t.Parallel()
	for _, threshold := range []int{-1, -100000} {
		got := Policy{FailureDisposition: &FailureDispositionPolicy{Threshold: threshold}}.FailureDispositionConfig()
		if got.Threshold != 2 {
			t.Errorf("negative threshold %d resolved to %d, want 2", threshold, got.Threshold)
		}
	}
	tiny := Policy{FailureDisposition: &FailureDispositionPolicy{Threshold: 1}}.FailureDispositionConfig()
	if tiny.Threshold != 1 {
		t.Errorf("a small positive override must still win: %+v", tiny)
	}
}

func TestFailureDisposition_LegacyStepAndCapKeysStillLoad(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "policy.json")
	body := `{"failure_disposition":{"stage":"enforce","threshold":4,"step":0.05,"cap":0.9}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	pol, err := Load(path)
	if err != nil {
		t.Fatalf("a policy with the removed step and cap keys must load: %v", err)
	}
	got := pol.FailureDispositionConfig()
	if !got.Enforce() || got.Threshold != 4 {
		t.Fatalf("legacy policy resolved to %+v, want enforce and threshold 4", got)
	}
}

func TestFailureDisposition_RetiredNamesAreRefusedOutsideTheirBlock(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"top level cap":  `{"cap":0.9}`,
		"chain step":     `{"chain":{"step":0.05}}`,
		"disposition up": `{"failure_disposition":{"stage":"enforce"},"step":1}`,
	} {
		path := filepath.Join(t.TempDir(), "policy.json")
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("%s: write fixture: %v", name, err)
		}
		if _, err := Load(path); !errors.Is(err, ErrUnknownKey) {
			t.Fatalf("%s: Load err = %v, want ErrUnknownKey", name, err)
		}
	}
}

func TestFailureDisposition_AMisspelledSiblingKeyIsStillRefused(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"failure_disposition":{"stp":0.05}}`), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	if _, err := Load(path); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("Load err = %v, want ErrUnknownKey", err)
	}
}
