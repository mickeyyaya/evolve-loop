package policy

import (
	"errors"
	"testing"
)

func TestPolicy_CPUTokenKeysReadFromPolicyJSONAndDefaultToZero(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		gates         string
		pool, console int
	}{
		"both keys":       {`"cpu_token_pool":8,"cpu_token_console":3`, 8, 3},
		"the pool only":   {`"cpu_token_pool":64`, 64, 0},
		"the console key": {`"cpu_token_console":14`, 0, 14},
		"neither key":     {`"base_red_rerun_seconds":90`, 0, 0},
	} {
		got := floorRetakeGates(t, tc.gates)
		if got.CPUTokenPool != tc.pool || got.CPUTokenConsole != tc.console {
			t.Errorf("%s: pool %d console %d, want %d and %d", name, got.CPUTokenPool, got.CPUTokenConsole, tc.pool, tc.console)
		}
	}
	if got := (Policy{}).GatesConfig(); got.CPUTokenPool != 0 || got.CPUTokenConsole != 0 {
		t.Errorf("an empty policy gave pool %d console %d, want 0 and 0 for the host default", got.CPUTokenPool, got.CPUTokenConsole)
	}
}

func TestPolicy_ACPUTokenValueBelowOneIsRefusedOnAnyHost(t *testing.T) {
	t.Parallel()
	for _, gates := range []string{`"cpu_token_pool":0`, `"cpu_token_pool":-1`, `"cpu_token_console":0`, `"cpu_token_console":-3`} {
		_, err := Parse([]byte(`{"gates":{` + gates + `}}`))
		if !errors.Is(err, ErrCPUTokenBelowOne) {
			t.Errorf("Parse of %s = %v, want ErrCPUTokenBelowOne", gates, err)
		}
	}
}
