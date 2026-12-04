package critpath

import (
	"testing"
	"time"
)

func TestExportedSymbols_AreNamedAndWorkThroughTheEntryPoint(t *testing.T) {
	t.Parallel()
	var (
		root  Span = span("P", "", 0, 10)
		child Span = span("A", "P", 0, 4)
	)
	res, err := Analyze([]Span{root, child}, "P", time.Millisecond)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	var (
		top  Node = res.Path[0]
		lead Node = res.Path[1]
		_    Off
		out  Result = res
	)
	if top.ID != "P" || top.Exclusive != sec(6) || lead.ID != "A" || lead.Improvement != sec(4) || len(out.Off) != 0 {
		t.Errorf("result = %+v", out)
	}
}
