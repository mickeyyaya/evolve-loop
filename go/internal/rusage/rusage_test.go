package rusage

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

func runHelper(t *testing.T, mode string) *os.ProcessState {
	t.Helper()
	cmd := exec.Command("/bin/sh", "-c", "i=0; while [ $i -lt 300000 ]; do i=$((i+1)); done")
	if err := cmd.Run(); err != nil {
		t.Fatalf("helper %s failed: %v", mode, err)
	}
	return cmd.ProcessState
}

func TestT0Rusage_OfMeasuresARealChildAndReportsNoneForNoProcess(t *testing.T) {
	t.Parallel()
	u, ok := Of(runHelper(t, "burn"))
	if !ok || u.UserS+u.SystemS <= 0 || u.PeakRSSMB <= 0 {
		t.Fatalf("Of(real child) = (%+v, %v), want measured CPU and RSS", u, ok)
	}
	if _, ok := Of(nil); ok {
		t.Fatal("Of(nil) must report no usage")
	}
	if _, ok := Of(&os.ProcessState{}); ok {
		t.Fatal("Of(state without rusage) must report no usage")
	}
}

func TestT0Rusage_SignaledExitCodeAndPeakRSSMB(t *testing.T) {
	t.Parallel()
	cmd := exec.Command("/bin/sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if got := ExitCode(cmd.ProcessState); got != 128+int(syscall.SIGTERM) {
		t.Errorf("ExitCode(SIGTERM) = %d, want %d", got, 128+int(syscall.SIGTERM))
	}
	if PeakRSSMB(67108864, "darwin") != 64 || PeakRSSMB(65536, "linux") != 64 {
		t.Error("PeakRSSMB unit conversion mismatch")
	}
}
