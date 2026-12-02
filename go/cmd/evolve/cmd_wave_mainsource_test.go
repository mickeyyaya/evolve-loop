package main

import (
	"strings"
	"testing"
)

func TestWaveNextStartsAtTheDefaultAndAtGitHubSource(t *testing.T) {
	t.Parallel()
	for _, policyBody := range []string{"", `{"integration":{"main_source":"github"}}`} {
		p := newWavePlane(t)
		if policyBody != "" {
			p.write(".evolve/policy.json", policyBody)
		}
		h := newWaveHarness()
		h.diskFree = func(string) (uint64, error) { return 1 << 30, nil }

		rc := h.run("next", "--json", "--project-root", p.root)

		if e := decodeWaveEnvelope(t, h.stdout.Bytes()); rc != 0 || e.Refused != "" || !e.Launched {
			t.Errorf("policy %q: rc = %d envelope = %+v; want the wave launched", policyBody, rc, e)
		}
	}
}

func TestWaveNextFailsLoudlyOnAnUnknownMainSource(t *testing.T) {
	t.Parallel()
	p := newWavePlane(t)
	p.write(".evolve/policy.json", `{"integration":{"main_source":"origin"}}`)
	h := newWaveHarness()

	rc := h.run("next", "--json", "--project-root", p.root)

	e := decodeWaveEnvelope(t, h.stdout.Bytes())
	if rc == 0 || e.Launched || !strings.Contains(e.Error, "integration.main_source") {
		t.Fatalf("rc = %d envelope = %+v; want a failure that names the key and no launch", rc, e)
	}
}
