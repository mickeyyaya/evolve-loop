package main

import (
	"strings"
	"testing"
)

func TestWaveNextRefusesLocalSourceBeforeLaneSupport(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {"--dry-run"}} {
		p := newWavePlane(t)
		p.write(".evolve/policy.json", `{"integration":{"main_source":"local"}}`)
		h := newWaveHarness()

		rc := h.run(append([]string{"next", "--json", "--project-root", p.root}, args...)...)

		e := decodeWaveEnvelope(t, h.stdout.Bytes())
		if rc != cliExitRefused || e.Refused != waveRefusedLocalSource || e.Launched {
			t.Fatalf("args %v: rc = %d envelope = %+v; want a %s refusal and no launch", args, rc, e, waveRefusedLocalSource)
		}
		for _, want := range []string{"integration.main_source", "local", "S3"} {
			if !strings.Contains(e.Error, want) {
				t.Errorf("args %v: the refusal %q does not name %q", args, e.Error, want)
			}
		}
		if len(e.Steps) != 0 || len(h.verbs.calls) != 0 {
			t.Errorf("args %v: steps %+v, verbs run %v; want no step run", args, e.Steps, h.verbs.calls)
		}
	}
}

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
