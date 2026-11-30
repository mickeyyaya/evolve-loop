package phasecmd

import (
	"bytes"
	"strings"
	"testing"
)

func TestPhaseWatchdogHelp_NamesTheSettingsTheWatchdogReadsAndNoRetiredPollKey(t *testing.T) {
	var stdout, stderr bytes.Buffer

	rc := RunPhaseWatchdog([]string{"--help"}, nil, &stdout, &stderr)

	help := stdout.String()
	if rc != 0 {
		t.Fatalf("rc %d stderr %q", rc, stderr.String())
	}
	for _, key := range []string{"stall_s", "watchdog_warn_pct", "watchdog_grace_s", "watchdog_disabled"} {
		if !strings.Contains(help, key) {
			t.Errorf("help %q does not name the setting %s", help, key)
		}
	}
	if strings.Contains(help, "watchdog_poll_s") {
		t.Errorf("help %q names watchdog_poll_s, a key with no reader", help)
	}
}
