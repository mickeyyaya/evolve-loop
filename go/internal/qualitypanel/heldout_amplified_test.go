package qualitypanel

import "testing"

func amplifiedMeasure(scope []string, checks ...AcceptanceCheck) HeldOutShareResult {
	return MeasureHeldOutShare(HeldOutShareInput{Checks: checks, BuilderScope: scope, Window: "cycle", Source: "s", Cycle: 3})
}

func amplifiedHeld(path string) AcceptanceCheck {
	return AcceptanceCheck{Path: path, Writer: "tdd", HandoffHash: "a", AuditHash: "a"}
}

func TestAmplified_HeldOutShare_Table(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		scope []string
		path  string
		want  int
	}{
		{"empty scope holds out any path", nil, "go/x/a_test.go", 1},
		{"sibling prefix directory is outside scope", []string{"go/internal/foo"}, "go/internal/foobar/x.go", 1},
		{"trailing slash scope covers child", []string{"go/internal/foo/"}, "go/internal/foo/x.go", 0},
		{"dot-dot resolving into scope is inside", []string{"go/internal/foo"}, "go/acs/../internal/foo/x.go", 0},
		{"dot-dot resolving out of scope is held", []string{"go/internal/foo"}, "go/internal/foo/../bar/x.go", 1},
		{"second scope entry applies", []string{"a", "go/internal/foo"}, "go/internal/foo/x.go", 0},
		{"deeply nested child is inside", []string{"go"}, "go/a/b/c/d.go", 0},
		{"exact scope path is inside", []string{"go/internal/foo"}, "go/internal/foo", 0},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			res := amplifiedMeasure(c.scope, amplifiedHeld(c.path))
			if res.Total != 1 || res.Held != c.want {
				t.Fatalf("held %d of %d, want %d of 1", res.Held, res.Total, c.want)
			}
		})
	}
}

func TestAmplified_HeldOutShare_WritersOtherThanBuildAreHeld(t *testing.T) {
	t.Parallel()
	var checks []AcceptanceCheck
	for _, w := range []string{"tdd", "scout", "test-amplification", "Build"} {
		c := amplifiedHeld("go/acs/x_test.go")
		c.Writer = w
		checks = append(checks, c)
	}
	res := amplifiedMeasure(nil, checks...)
	if res.Held != 4 || res.Total != 4 {
		t.Fatalf("held %d of %d, want 4 of 4", res.Held, res.Total)
	}
}

func TestAmplified_HeldOutShare_EmptyHashesNeverMatch(t *testing.T) {
	t.Parallel()
	c := amplifiedHeld("go/acs/x_test.go")
	c.HandoffHash, c.AuditHash = "", ""
	res := amplifiedMeasure(nil, c)
	if res.Held != 0 || res.Total != 1 {
		t.Fatalf("held %d of %d, want 0 of 1", res.Held, res.Total)
	}
}

func TestAmplified_HeldOutShare_ManyChecksCount(t *testing.T) {
	t.Parallel()
	var checks []AcceptanceCheck
	for i := 0; i < 1000; i++ {
		c := amplifiedHeld("go/acs/x_test.go")
		if i%4 == 0 {
			c.AuditHash = "changed"
		}
		checks = append(checks, c)
	}
	res := amplifiedMeasure(nil, checks...)
	if res.Held != 750 || res.Total != 1000 || res.TQ4.N != 1000 {
		t.Fatalf("held %d of %d n %d", res.Held, res.Total, res.TQ4.N)
	}
}

func TestAmplified_HeldOutShare_NoChecksIsZeroTotal(t *testing.T) {
	t.Parallel()
	res := amplifiedMeasure([]string{"go"})
	if res.Held != 0 || res.Total != 0 || res.TQ4.N != 0 || res.TQ4.Index != "TQ4" {
		t.Fatalf("got %+v", res)
	}
}

func TestAmplified_HeldOutShare_DoesNotMutateInput(t *testing.T) {
	t.Parallel()
	checks := []AcceptanceCheck{amplifiedHeld("go/a/../b/x.go")}
	scope := []string{"go/b/"}
	MeasureHeldOutShare(HeldOutShareInput{Checks: checks, BuilderScope: scope})
	if checks[0].Path != "go/a/../b/x.go" || scope[0] != "go/b/" {
		t.Fatalf("input mutated: %v %v", checks, scope)
	}
}
