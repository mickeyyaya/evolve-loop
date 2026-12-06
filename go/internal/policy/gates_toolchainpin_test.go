package policy

import "testing"

func TestPolicy_ToolchainPinReadsFromTheGatesKeyAndDefaultsOff(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		gates string
		want  bool
	}{
		"the key on":  {`"toolchain_pin":true`, true},
		"the key off": {`"toolchain_pin":false`, false},
		"no key":      {`"base_red_rerun_seconds":90`, false},
	} {
		if got := floorRetakeGates(t, tc.gates).ToolchainPin; got != tc.want {
			t.Errorf("%s: ToolchainPin = %v, want %v", name, got, tc.want)
		}
	}
	if (Policy{}).GatesConfig().ToolchainPin {
		t.Error("an empty policy turned the toolchain pin on")
	}
}
