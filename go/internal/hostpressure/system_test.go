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

func TestSystemReader_ReadsTheRealHostOrReportsWhy(t *testing.T) {
	t.Parallel()
	reading, err := SystemReader()()
	if err == nil && reading.CPUs < 1 {
		t.Fatalf("reading = %+v, want a core count when the host is readable", reading)
	}
}
