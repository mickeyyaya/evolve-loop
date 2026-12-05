package hostpressure

import "testing"

func TestSystemRun_RunsARealCommandAndReportsAFailure(t *testing.T) {
	t.Parallel()
	out, err := SystemRun("echo", "hi")
	if err != nil || string(out) != "hi\n" {
		t.Fatalf("out %q err %v", out, err)
	}
	if _, err := SystemRun("/nonexistent/binary"); err == nil {
		t.Fatal("want an error from a missing binary")
	}
}

func TestSystemLoadReader_ReadsTheRealLoadOrReportsWhy(t *testing.T) {
	t.Parallel()
	reading, err := SystemLoadReader()()
	if err == nil && (reading.CPUs < 1 || reading.Load1 < 0) {
		t.Fatalf("reading = %+v, want a core count and a load when the host is readable", reading)
	}
}

func TestSystemReader_ReadsTheRealHostOrReportsWhy(t *testing.T) {
	t.Parallel()
	reading, err := SystemReader()()
	if err == nil && reading.CPUs < 1 {
		t.Fatalf("reading = %+v, want a core count when the host is readable", reading)
	}
}
