package hostpressure

import (
	"errors"
	"testing"
)

func TestReader_ReadLoadNeedsOnlyTheLoadAverageAndTheCPUCount(t *testing.T) {
	t.Parallel()
	linux := host{files: map[string]string{"/proc/loadavg": "2.50 1.00 0.50 1/100 123\n"}}
	darwin := host{outputs: map[string]string{keyLoad: "{ 3.00 2.00 1.00 }\n"}}
	cases := []struct {
		name string
		host host
		want float64
	}{{"linux", linux, 2.5}, {"darwin", darwin, 3}}
	for _, c := range cases {
		got, err := c.host.reader(2).ReadLoad()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got.Load1 != c.want || got.CPUs != 2 || got.LoadPerCore() != c.want/2 {
			t.Errorf("%s: reading = %+v, want load %v on 2 CPUs", c.name, got, c.want)
		}
	}
}

func TestReader_ReadLoadReportsAnUnreadableLoadAverage(t *testing.T) {
	t.Parallel()
	if _, err := (host{}).reader(2).ReadLoad(); !errors.Is(err, errBoom) {
		t.Errorf("err = %v, want the sysctl failure", err)
	}
	bad := host{files: map[string]string{"/proc/loadavg": "x\n"}}
	if _, err := bad.reader(2).ReadLoad(); !errors.Is(err, ErrMissingField) {
		t.Errorf("err = %v, want ErrMissingField", err)
	}
}
