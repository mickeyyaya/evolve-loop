// Package testtelemetry names the environment keys that testrusage and spawnshim share.
// See docs/architecture/packages/internal-testtelemetry.md.
package testtelemetry

const (
	PackageEnv  = "TESTRUSAGE_PKG"
	SpawnOutEnv = "TESTRUSAGE_SPAWN_OUT"
)
