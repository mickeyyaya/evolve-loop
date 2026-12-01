package integration

import (
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
)

func TestPackageTestArgv_IsAGoTestOfTheOnePackage(t *testing.T) {
	t.Parallel()
	argv := PackageTestArgv("./internal/beta/...")
	if !slices.Equal([]string{argv[0], argv[1]}, []string{"go", "test"}) || argv[len(argv)-1] != "./internal/beta/..." || !slices.Contains(argv, "-count=1") {
		t.Errorf("PackageTestArgv = %v, want go test -count=1 with the package last", argv)
	}
}

func TestPackageTestArgv_CarriesNoParallelismFlagInALane(t *testing.T) {
	t.Setenv(ipcenv.FleetWidthKey, "4")
	t.Setenv(ipcenv.FleetLiveWidthKey, "")
	want := []string{"go", "test", "-count=1", "./p"}
	if got := PackageTestArgv("./p"); !slices.Equal(got, want) {
		t.Errorf("PackageTestArgv in a lane = %v, want %v", got, want)
	}
}
