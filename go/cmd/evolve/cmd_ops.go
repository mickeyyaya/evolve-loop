package main

import "github.com/mickeyyaya/evolve-loop/go/internal/cli/opscmd"

func init() {
	registerVerb(subcommand{Name: "doctor", Summary: "Probe environment", Group: "setup", Run: opscmd.RunDoctor})
	registerVerb(subcommand{Name: "console-lease", Summary: "Time-bounded operator lease for runtime-tree paths (ADR-0080 S4)", Group: "ship", Run: opscmd.RunConsoleLease})
	registerVerb(subcommand{Name: "changelog-gen", Summary: "Generate changelog from git log", Group: "release", Run: opscmd.RunChangelogGen})
	registerVerb(subcommand{Name: "version-bump", Summary: "Atomic version bump", Group: "release", Run: opscmd.RunVersionBump})
	registerVerb(subcommand{Name: "marketplace-poll", Summary: "Verify marketplace propagation", Group: "release", Run: opscmd.RunMarketplacePoll})
	registerVerb(subcommand{Name: "release-preflight", Summary: "Pre-publish 5-step gate", Group: "release", Run: opscmd.RunReleasePreflight})
	registerVerb(subcommand{Name: "rollback", Summary: "Auto-revert failed release", Group: "release", Run: opscmd.RunRollback})
	registerVerb(subcommand{Name: "release", Aliases: []string{"release-pipeline"}, Summary: "Self-healing release pipeline", Group: "release", Run: opscmd.RunReleasePipeline})
	registerVerb(subcommand{Name: "release-consistency", Summary: "Verify version markers", Group: "release", Run: opscmd.RunReleaseConsistency})
}
