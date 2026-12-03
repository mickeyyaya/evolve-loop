package testtelemetry

import "testing"

func TestAPICoverNamed(t *testing.T) {
	t.Parallel()
	if PackageEnv != "TESTRUSAGE_PKG" || SpawnOutEnv != "TESTRUSAGE_SPAWN_OUT" {
		t.Fatalf("key names changed: %q %q", PackageEnv, SpawnOutEnv)
	}
}
