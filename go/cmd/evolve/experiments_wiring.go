package main

import (
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridgechain"
	"github.com/mickeyyaya/evolve-loop/go/internal/cliroute"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/harnessversion"
	"github.com/mickeyyaya/evolve-loop/go/internal/hostpressure"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/llmroute"
	"github.com/mickeyyaya/evolve-loop/go/internal/looppreflight"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

type stampHost struct {
	loadAverage func() (float64, bool)
	liveWidth   func() (int, bool)
	buildSeat   func(cycleID int) (cli, tier string, ok bool)
	servedModel func(cli, tier string) (string, bool)
	cliVersion  func(cli string) (string, bool)
}

func (h stampHost) covariates(cycleID int) cyclestate.Covariates {
	var found cyclestate.Covariates
	if load, ok := h.loadAverage(); ok {
		found.LoadAvg1 = &load
	}
	if width, ok := h.liveWidth(); ok {
		found.LiveWidth = &width
	}
	cli, tier, ok := h.buildSeat(cycleID)
	if !ok {
		return found
	}
	if version, known := h.cliVersion(cli); known {
		found.CLIVersion = version
	}
	if model, known := h.servedModel(cli, tier); known {
		found.ServedModel = model
	}
	return found
}

func loadFromReader(read func() (hostpressure.Reading, error)) (float64, bool) {
	reading, err := read()
	if err != nil {
		return 0, false
	}
	return reading.Load1, true
}

func buildSeatOf(resolve func(cliroute.Request) (cliroute.Decision, error), projectRoot string) func(int) (string, string, bool) {
	return func(cycleID int) (string, string, bool) {
		decision, err := resolve(cliroute.Request{Agent: "build", Phase: "build", ProjectRoot: projectRoot, DefaultModel: unsetDispatchTier, Cycle: cycleID})
		if err != nil || len(decision.Plan.Candidates) == 0 {
			return "", "", false
		}
		return decision.Plan.Candidates[0], decision.Plan.Model, true
	}
}

func cliVersionFrom(evolveDir string) func(string) (string, bool) {
	return func(cli string) (string, bool) {
		return looppreflight.CachedCLIVersion(evolveDir, llmroute.Binary(cli))
	}
}

func productionStampSources(projectRoot, evolveDir string, resolve func(cliroute.Request) (cliroute.Decision, error)) core.StampSources {
	host := stampHost{
		loadAverage: func() (float64, bool) { return loadFromReader(hostpressure.SystemReader()) },
		liveWidth: func() (int, bool) {
			return lanebudget.ReadLiveWidth(filepath.Join(evolveDir, lanebudget.LiveWidthFile))
		},
		buildSeat:   buildSeatOf(resolve, projectRoot),
		servedModel: bridgechain.ServedModel,
		cliVersion:  cliVersionFrom(evolveDir),
	}
	return core.StampSources{
		Covariates:     host.covariates,
		HarnessVersion: func() (string, error) { return harnessversion.Of(projectRoot) },
	}
}

func experimentStampOption(projectRoot, evolveDir string, pol policy.Policy, policyErr error, resolve func(cliroute.Request) (cliroute.Decision, error)) []core.Option {
	policyPath := filepath.Join(projectRoot, ".evolve", "policy.json")
	return experimentOptions(pol, policyErr, policyPath, productionStampSources(projectRoot, evolveDir, resolve))
}

func experimentOptions(pol policy.Policy, loadErr error, policyPath string, sources core.StampSources) []core.Option {
	if loadErr != nil {
		return nil
	}
	return []core.Option{core.WithExperiments(pol, policyPath, sources)}
}
