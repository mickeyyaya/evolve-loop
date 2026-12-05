package tokenreport

import (
	"bytes"
	"testing"
)

func TestAPICover_NamedExports(t *testing.T) {
	t.Parallel()
	if Unset != "(unset)" || len(Dimensions) != 6 {
		t.Fatalf("Unset=%q Dimensions=%v", Unset, Dimensions)
	}
	if got := (Tokens{Input: 1}).Add(Tokens{Output: 2}); got != (Tokens{Input: 1, Output: 2}) {
		t.Fatalf("Add = %+v", got)
	}
	w := DefaultWeights()
	if w != (Weights{Input: 1, CacheWrite: 1.25, CacheRead: 0.1, Output: 5}) {
		t.Fatalf("DefaultWeights = %+v", w)
	}
	if w.CWU(Tokens{Input: 1_000_000}) != 1 {
		t.Fatal("CWU of one million input tokens must be 1")
	}
	set := WeightSet{"claude": {Input: 2}}
	if set.For("claude-tmux").Input != 2 || set.For("codex").Input != 1 {
		t.Fatal("WeightSet.For must resolve the family and degrade to the defaults")
	}
	if ErrUnknownWeight == nil || ErrNegativeWeight == nil || ErrUnknownDimension == nil {
		t.Fatal("sentinel errors must be set")
	}
	if _, err := LoadWeights(t.TempDir() + "/none.json"); err != nil {
		t.Fatal(err)
	}
	if r, err := ParseRange("3-4"); err != nil || r != (Range{Lo: 3, Hi: 4}) {
		t.Fatalf("ParseRange = %v %v", r, err)
	}
	if d, err := ParseDimensions("phase"); err != nil || len(d) != 1 {
		t.Fatalf("ParseDimensions = %v %v", d, err)
	}
	rep, err := Build(t.TempDir(), Selection{Last: 1}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	Render(&out, rep)
	if out.Len() == 0 {
		t.Fatal("Render wrote nothing")
	}
	_ = Group{}
	_ = Wave{}
	_ = Report{}
}
