package main

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciwatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/cli/landcmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func localCIOfPlane(plane string, warn io.Writer) integration.LocalCI {
	env := productionIntegrationEnv(plane, time.Now())
	return env.localCI(integration.Repo{Dir: plane, Git: env.Git}, plane, warn)
}

func shipMainCIOf(main mainsource.Main, projectRoot string, warn io.Writer) ciwatch.Fetcher {
	if main.Source != policy.MainSourceLocal {
		return landcmd.MainCIFetcher(projectRoot, warn)
	}
	return landcmd.NewLocalRuns(localCIOfPlane(main.Plane, warn)).LatestRunOn
}

func classifyLocalCI(root string, warn io.Writer) (integration.LocalCI, bool, error) {
	main, err := mainsource.Resolve(context.Background(), root)
	switch {
	case err != nil:
		return integration.LocalCI{}, false, fmt.Errorf("read the main source: %w", err)
	case main.Source != policy.MainSourceLocal:
		return integration.LocalCI{}, false, nil
	}
	return localCIOfPlane(main.Plane, warn), true, nil
}
