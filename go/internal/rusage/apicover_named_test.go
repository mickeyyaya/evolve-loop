package rusage

import (
	"os"
	"testing"
)

func TestAPICover_NamedExports(t *testing.T) {
	t.Parallel()
	var u Usage
	if _, measured := Of(nil); measured {
		t.Fatalf("Of(nil) must be false, got %+v", u)
	}
	if PeakRSSMB(1<<20, "darwin") != 1 {
		t.Fatal("PeakRSSMB(1MiB, darwin) != 1")
	}
	if ExitCode(nil) != -1 {
		t.Fatal("ExitCode(nil) != -1")
	}
	if ExitCode(&os.ProcessState{}) != 0 {
		t.Fatal("ExitCode(zero state) != 0")
	}
}
