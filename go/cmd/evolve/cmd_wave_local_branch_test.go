package main

import (
	"errors"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

func TestCheckWaveMainSourceAtLocalFailsClosedOnAPolicyThatDoesNotLoad(t *testing.T) {
	t.Parallel()
	h := newUnitOfLocalHub(t, `{}`)
	writeShipPolicy(t, h.j.work.Dir, `{"integration":{"main_source":"local"},"fleet":{"integration":{"stage":"bogus"}}}`)

	err := checkWaveMainSource(waveEnv{mainCI: func(string) wavehealth.CIState { return greenHeadCI }}, wavePlaneDirs{root: h.unit}, nil)

	var refusal *waveRefusal
	if err == nil || errors.As(err, &refusal) {
		t.Fatalf("err = %v; want the policy error and no launch, even with a green head", err)
	}
}

func TestCheckWaveMainSourceAtLocalRefusesWhenNoMainCIPortIsWired(t *testing.T) {
	t.Parallel()
	root := routingRootPolicy(t, localPolicy)

	err := checkWaveMainSource(waveEnv{}, wavePlaneDirs{root: root}, nil)

	var refusal *waveRefusal
	if !errors.As(err, &refusal) || refusal.code != waveRefusedLocalSource {
		t.Fatalf("err = %v; want the %s refusal, because an unread head is not green", err, waveRefusedLocalSource)
	}
}

func TestRefuseEnforceAtLocal(t *testing.T) {
	t.Parallel()
	local := func(root string) mainsource.Main {
		return mainsource.Main{Source: policy.MainSourceLocal, Plane: root}
	}
	if err := refuseEnforceAtLocal(mainsource.Main{Source: policy.MainSourceGitHub, Plane: routingRootPolicy(t, localEnforcePolicy)}); err != nil {
		t.Errorf("github: err = %v; want nil, because the stage enforce is a github path", err)
	}
	if err := refuseEnforceAtLocal(local(routingRootPolicy(t, localPolicy))); err != nil {
		t.Errorf("local shadow: err = %v; want nil", err)
	}
	if err := refuseEnforceAtLocal(local(routingRootPolicy(t, localEnforcePolicy))); !errors.Is(err, integration.ErrEnforceAtLocal) {
		t.Errorf("local enforce: err = %v; want ErrEnforceAtLocal", err)
	}
	if err := refuseEnforceAtLocal(local(routingRootPolicy(t, `{"integration":`))); err == nil {
		t.Error("a plane policy that does not parse: err = nil; want the load error")
	}
	if err := refuseEnforceAtLocal(local(routingRootPolicy(t, `{"fleet":{"integration":{"stage":"bogus"}}}`))); err == nil {
		t.Error("an unknown stage: err = nil; want the stage error")
	}
}
