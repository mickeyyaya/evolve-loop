package policy_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestObserverPolicy_TheWatchdogPollKeyIsRetiredWithItsReader(t *testing.T) {
	t.Parallel()
	typ := reflect.TypeOf(policy.ObserverPolicy{})
	for i := 0; i < typ.NumField(); i++ {
		if tag := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]; tag == "watchdog_poll_s" {
			t.Errorf("field %s still carries the key watchdog_poll_s: the phase watchdog wakes on writes and reads no poll interval", typ.Field(i).Name)
		}
	}
	encoded, err := json.Marshal(policy.Policy{}.ObserverConfig())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "watchdog_poll_s") {
		t.Errorf("the compiled observer defaults still name watchdog_poll_s: %s", encoded)
	}
}

func TestObserverConfig_APolicyFileThatStillNamesTheRetiredKeyLoadsAndKeepsEveryOtherSetting(t *testing.T) {
	t.Parallel()
	var p policy.Policy
	body := `{"observer":{"stall_s":900,"watchdog_poll_s":20,"watchdog_warn_pct":80,"watchdog_grace_s":30,"watchdog_disabled":true}}`
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatalf("a policy file that names the retired key must still load: %v", err)
	}

	got := p.ObserverConfig()

	if *got.StallS != 900 || *got.WatchdogWarnPct != 80 || *got.WatchdogGraceS != 30 || !got.WatchdogDisabled {
		t.Errorf("observer = stall %d warn %d grace %d disabled %v, want 900 80 30 true", *got.StallS, *got.WatchdogWarnPct, *got.WatchdogGraceS, got.WatchdogDisabled)
	}
}
