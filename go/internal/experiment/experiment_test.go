package experiment

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"go/build"
	"math"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func row(id string, weights []int, key string) policy.Experiment {
	return policy.Experiment{
		ID:     id,
		Class:  "A",
		Design: policy.DesignConcurrent,
		Unit:   policy.UnitCycle,
		Variants: []policy.ExperimentVariant{
			{Name: "control", Policy: map[string]any{key: "off"}},
			{Name: "treatment", Policy: map[string]any{key: "enforce"}},
		},
		Allocation: weights,
	}
}

func unitWithArm(t *testing.T, r policy.Experiment, arm string) string {
	t.Helper()
	for i := range 1000 {
		unit := strconv.Itoa(i)
		if got, err := Assign(r, unit); err == nil && got == arm {
			return unit
		}
	}
	t.Fatalf("no unit of 1000 draws arm %q", arm)
	return ""
}

func TestAssign_IsDeterministicForTheExperimentAndTheUnit(t *testing.T) {
	r := row("exp-a", []int{50, 50}, "cover_changed.stage")
	other := row("exp-b", []int{50, 50}, "cover_changed.stage")
	differ := 0
	for i := range 200 {
		unit := strconv.Itoa(i)
		first, err := Assign(r, unit)
		if err != nil {
			t.Fatal(err)
		}
		again, _ := Assign(r, unit)
		if first != again {
			t.Fatalf("unit %s drew %q then %q", unit, first, again)
		}
		if second, _ := Assign(other, unit); second != first {
			differ++
		}
	}
	if differ == 0 {
		t.Fatal("two experiments drew the same arm for each of 200 units: the experiment id is not in the hash")
	}
	if differ == 200 {
		t.Fatal("two experiments never agree: the draw is not a function of the unit")
	}
}

func TestAssign_HashesTheExperimentIDThenTheUnitIDWithSHA256(t *testing.T) {
	r := row("pinned", []int{50, 50}, "cover_changed.stage")
	for i := range 64 {
		unit := strconv.Itoa(i)
		sum := sha256.Sum256([]byte("pinned\x00" + unit))
		u := float64(binary.BigEndian.Uint64(sum[:8])>>11) / (1 << 53)
		want := "control"
		if u >= 0.5 {
			want = "treatment"
		}
		if got, _ := Assign(r, unit); got != want {
			t.Fatalf("unit %s: Assign = %q, want %q for the number %.6f", unit, got, want, u)
		}
	}
}

func TestAssign_FollowsTheAllocationOverManyUnits(t *testing.T) {
	const units = 10000
	const z999 = 3.2905
	for _, share := range []int{50, 30, 10} {
		r := row("share-"+strconv.Itoa(share), []int{share, 100 - share}, "cover_changed.stage")
		first := 0
		for i := range units {
			arm, err := Assign(r, strconv.Itoa(i))
			if err != nil {
				t.Fatal(err)
			}
			if arm == "control" {
				first++
			}
		}
		p := float64(share) / 100
		band := z999 * math.Sqrt(units*p*(1-p))
		if diff := math.Abs(float64(first) - units*p); diff > band {
			t.Fatalf("share %d: %d of %d in the first arm, off by %.1f, band %.1f", share, first, units, diff, band)
		}
	}
}

func TestAssign_AnArmWithNoWeightIsNeverDrawn(t *testing.T) {
	for i := range 500 {
		unit := strconv.Itoa(i)
		if arm, _ := Assign(row("all-first", []int{100, 0}, "cover_changed.stage"), unit); arm != "control" {
			t.Fatalf("unit %s drew %q with weights 100/0", unit, arm)
		}
		if arm, _ := Assign(row("all-last", []int{0, 100}, "cover_changed.stage"), unit); arm != "treatment" {
			t.Fatalf("unit %s drew %q with weights 0/100", unit, arm)
		}
	}
}

func TestAssign_ADuetHasNoAllocationToDrawFrom(t *testing.T) {
	r := row("duet", nil, "cover_changed.stage")
	r.Design = policy.DesignDuet
	if _, err := Assign(r, "1"); !errors.Is(err, ErrNoAllocation) {
		t.Fatalf("got %v, want ErrNoAllocation", err)
	}
}

func TestAssign_AMismatchedOrEmptyAllocationIsRefused(t *testing.T) {
	for name, weights := range map[string][]int{"zeros": {0, 0}, "short": {100}, "long": {40, 30, 30}} {
		if _, err := Assign(row("refused", weights, "cover_changed.stage"), "1"); !errors.Is(err, ErrNoAllocation) {
			t.Fatalf("%s: got %v, want ErrNoAllocation", name, err)
		}
	}
}

func TestAssign_ReadsNoEnvironmentAndNoClock(t *testing.T) {
	banned := []string{"os", "time", "os/exec", "io/ioutil", "math/rand", "math/rand/v2", "net/http", "syscall"}
	pkg, err := build.ImportDir(".", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, imported := range pkg.Imports {
		if slices.Contains(banned, imported) {
			t.Fatalf("the package imports %q: the assignment may read only the row and the unit id", imported)
		}
	}
}

func canonicalHash(t *testing.T, p policy.Policy) string {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}
	canonical, err := json.Marshal(generic)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

func TestConfigHash_IsTheHashOfTheCanonicalResolvedPolicy(t *testing.T) {
	base := policy.Policy{
		MandatoryPhases: []string{"scout", "audit"},
		Pins:            map[string]policy.Pin{"build": {CLI: "claude", Model: "opus"}, "audit": {CLI: "claude", Model: "sonnet"}},
		CoverChanged:    &policy.CoverChangedPolicy{Stage: "shadow"},
	}
	got, err := ConfigHash(base)
	if err != nil {
		t.Fatal(err)
	}
	if want := canonicalHash(t, base); got != want {
		t.Fatalf("ConfigHash = %s, want %s", got, want)
	}
	changed := base
	changed.CoverChanged = &policy.CoverChangedPolicy{Stage: "enforce"}
	if other, _ := ConfigHash(changed); other == got {
		t.Fatal("a changed value kept the hash")
	}
	if len(got) != 64 {
		t.Fatalf("hash length %d, want 64 hex digits", len(got))
	}
}

func TestResolve_TheArmOverlaysItsVariantMapOntoTheBasePolicy(t *testing.T) {
	r := row("overlay", []int{50, 50}, "cover_changed.stage")
	base := policy.Policy{
		Pins:         map[string]policy.Pin{"build": {CLI: "claude", Model: "opus"}},
		CoverChanged: &policy.CoverChangedPolicy{Stage: "shadow", SingleRun: "enforce"},
		Experiments:  []policy.Experiment{r},
	}
	byArm := map[string]Resolution{}
	for _, arm := range []string{"control", "treatment"} {
		res, err := Resolve(base, policy.UnitCycle, unitWithArm(t, r, arm))
		if err != nil {
			t.Fatal(err)
		}
		byArm[arm] = res
		if want := []cyclestate.ExperimentArm{{Experiment: "overlay", Arm: arm}}; !reflect.DeepEqual(res.Arms, want) {
			t.Fatalf("arms = %v, want %v", res.Arms, want)
		}
		if res.Policy.Pins["build"].Model != "opus" || res.Policy.CoverChanged.SingleRun != "enforce" {
			t.Fatalf("the overlay lost a base value: %+v", res.Policy)
		}
		if len(res.Policy.Experiments) != 0 {
			t.Fatal("the resolved policy keeps the experiments table")
		}
		if want := canonicalHash(t, res.Policy); res.ConfigHash != want {
			t.Fatalf("%s: config_hash %s, want the hash of the resolved policy %s", arm, res.ConfigHash, want)
		}
	}
	if got := byArm["control"].Policy.CoverChanged.Stage; got != "off" {
		t.Fatalf("control stage = %q, want off", got)
	}
	if got := byArm["treatment"].Policy.CoverChanged.Stage; got != "enforce" {
		t.Fatalf("treatment stage = %q, want enforce", got)
	}
	if byArm["control"].ConfigHash == byArm["treatment"].ConfigHash {
		t.Fatal("two arms with two values share one config_hash")
	}
	if base.CoverChanged.Stage != "shadow" {
		t.Fatal("Resolve changed the base policy")
	}
}

func TestResolve_SeveralExperimentsDrawTheirArmsOnTheirOwn(t *testing.T) {
	first := row("first", []int{50, 50}, "cover_changed.stage")
	second := row("second", []int{50, 50}, "cover_changed.single_run")
	base := policy.Policy{Experiments: []policy.Experiment{first, second}}
	seen := map[string]bool{}
	for i := range 200 {
		res, err := Resolve(base, policy.UnitCycle, strconv.Itoa(i))
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Arms) != 2 || res.Arms[0].Experiment != "first" || res.Arms[1].Experiment != "second" {
			t.Fatalf("arms = %v", res.Arms)
		}
		seen[res.Arms[0].Arm+"/"+res.Arms[1].Arm] = true
	}
	if len(seen) != 4 {
		t.Fatalf("200 units drew %d of the 4 arm pairs: %v", len(seen), seen)
	}
}

func TestResolve_OnlyACycleRowOfAnAllocatedDesignActsOnACycle(t *testing.T) {
	landing := row("landing", []int{50, 50}, "cover_changed.stage")
	landing.Unit = "landing"
	duet := row("duet", nil, "cover_changed.single_run")
	duet.Design = policy.DesignDuet
	duet.Unit = policy.UnitCycle
	base := policy.Policy{Experiments: []policy.Experiment{landing, duet}}
	res, err := Resolve(base, policy.UnitCycle, "7")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Arms) != 0 {
		t.Fatalf("arms = %v, want none", res.Arms)
	}
}

func TestExperimentsTable_ARemovedRowGivesTheBasePolicy(t *testing.T) {
	r := row("ended", []int{0, 100}, "cover_changed.stage")
	base := policy.Policy{CoverChanged: &policy.CoverChangedPolicy{Stage: "shadow"}}
	with := base
	with.Experiments = []policy.Experiment{r}
	live, err := Resolve(with, policy.UnitCycle, "1")
	if err != nil || live.Policy.CoverChanged.Stage != "enforce" {
		t.Fatalf("a live row must change the policy: %v %+v", err, live.Policy.CoverChanged)
	}
	ended, err := Resolve(base, policy.UnitCycle, "1")
	if err != nil {
		t.Fatal(err)
	}
	if len(ended.Arms) != 0 || !reflect.DeepEqual(ended.Policy, base) {
		t.Fatalf("a removed row must give the base policy: arms=%v policy=%+v", ended.Arms, ended.Policy)
	}
	if want := canonicalHash(t, base); ended.ConfigHash != want {
		t.Fatalf("config_hash = %s, want the hash of the base policy %s", ended.ConfigHash, want)
	}
}

func failingMarshalAt(t *testing.T, failAt int) {
	t.Helper()
	prev := marshalJSON
	t.Cleanup(func() { marshalJSON = prev })
	calls := 0
	marshalJSON = func(v any) ([]byte, error) {
		calls++
		if calls == failAt {
			return nil, errors.New("forced marshal failure")
		}
		return prev(v)
	}
}

func TestConfigHash_AMarshalFailureIsReturnedNotHidden(t *testing.T) {
	for failAt := 1; failAt <= 2; failAt++ {
		failingMarshalAt(t, failAt)
		if hash, err := ConfigHash(policy.Policy{}); err == nil || hash != "" {
			t.Fatalf("marshal call %d failed but got %q %v", failAt, hash, err)
		}
	}
}

func TestToDocument_APolicyThatDoesNotMarshalToAnObjectIsRefused(t *testing.T) {
	prev := marshalJSON
	t.Cleanup(func() { marshalJSON = prev })
	marshalJSON = func(any) ([]byte, error) { return []byte("[1]"), nil }
	if _, err := toDocument(policy.Policy{}); err == nil {
		t.Fatal("an array is not a policy document")
	}
}

func TestResolve_AnOverlayThatCannotBeMarshalledFailsLoudly(t *testing.T) {
	r := row("nan", []int{0, 100}, "cover_changed.stage")
	r.Variants[1].Policy = map[string]any{"cover_changed.stage": math.NaN()}
	if _, err := Resolve(policy.Policy{Experiments: []policy.Experiment{r}}, policy.UnitCycle, "1"); err == nil {
		t.Fatal("a NaN value cannot be written as JSON")
	}
	good := row("good", []int{0, 100}, "cover_changed.stage")
	base := policy.Policy{Experiments: []policy.Experiment{good}}
	failingMarshalAt(t, 1)
	if _, err := Resolve(base, policy.UnitCycle, "1"); err == nil {
		t.Fatal("a failed document marshal must fail the resolve")
	}
}

func TestResolve_AConfigHashFailureFailsTheResolve(t *testing.T) {
	failingMarshalAt(t, 2)
	if _, err := Resolve(policy.Policy{}, policy.UnitCycle, "1"); err == nil {
		t.Fatal("a failed canonical marshal must fail the resolve")
	}
}

func overlappingRow() policy.Experiment {
	r := row("overlap", []int{0, 100}, "cover_changed.stage")
	r.Variants[1].Policy = map[string]any{
		"cover_changed":       map[string]any{"stage": "off", "single_run": "off"},
		"cover_changed.stage": "enforce",
	}
	return r
}

func TestResolve_TheSameRowAndUnitAlwaysGiveOneConfigHash(t *testing.T) {
	first, err := Resolve(policy.Policy{Experiments: []policy.Experiment{overlappingRow()}}, policy.UnitCycle, "1")
	if err != nil {
		t.Fatal(err)
	}
	for range 200 {
		again, err := Resolve(policy.Policy{Experiments: []policy.Experiment{overlappingRow()}}, policy.UnitCycle, "1")
		if err != nil {
			t.Fatal(err)
		}
		if again.ConfigHash != first.ConfigHash {
			t.Fatalf("one row and one unit gave two hashes: stage %q then %q", first.Policy.CoverChanged.Stage, again.Policy.CoverChanged.Stage)
		}
	}
	if first.Policy.CoverChanged.Stage != "enforce" || first.Policy.CoverChanged.SingleRun != "off" {
		t.Fatalf("the keys apply in sorted order, the longer key last: %+v", first.Policy.CoverChanged)
	}
}

func TestResolve_ACallersVariantMapIsNeverChanged(t *testing.T) {
	r := overlappingRow()
	want := map[string]any{
		"cover_changed":       map[string]any{"stage": "off", "single_run": "off"},
		"cover_changed.stage": "enforce",
	}
	base := policy.Policy{Experiments: []policy.Experiment{r}}
	if _, err := Resolve(base, policy.UnitCycle, "1"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Variants[1].Policy, want) {
		t.Fatalf("Resolve changed the variant map: %v", r.Variants[1].Policy)
	}
}

func TestResolve_AListValueIsCopiedBeforeItIsLaidOver(t *testing.T) {
	phases := []any{"scout", "build"}
	r := row("list", []int{0, 100}, "cover_changed.stage")
	r.Variants[1].Policy = map[string]any{"mandatory_phases": phases}
	res, err := Resolve(policy.Policy{Experiments: []policy.Experiment{r}}, policy.UnitCycle, "1")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"scout", "build"}; !reflect.DeepEqual(res.Policy.MandatoryPhases, want) {
		t.Fatalf("mandatory_phases = %v, want %v", res.Policy.MandatoryPhases, want)
	}
	phases[0] = "changed"
	if res.Policy.MandatoryPhases[0] != "scout" {
		t.Fatal("the resolved policy shares the list of the variant map")
	}
}

func TestResolve_ATypoInANestedFieldIsRefused(t *testing.T) {
	r := row("typo", []int{0, 100}, "cover_changed.stage")
	r.Variants[1].Policy = map[string]any{"cover_changed": map[string]any{"typo": 1}}
	if _, err := Resolve(policy.Policy{Experiments: []policy.Experiment{r}}, policy.UnitCycle, "1"); !errors.Is(err, policy.ErrUnknownKey) {
		t.Fatalf("got %v, want policy.ErrUnknownKey", err)
	}
}

func TestResolve_ABadVariantValueFailsLoudly(t *testing.T) {
	r := row("bad-value", []int{0, 100}, "cover_changed.stage")
	r.Variants[1].Policy = map[string]any{"cover_changed.stage": 5}
	_, err := Resolve(policy.Policy{Experiments: []policy.Experiment{r}}, policy.UnitCycle, "1")
	if err == nil {
		t.Fatal("a number for a string key must fail")
	}
	r.Allocation = nil
	r.Design = policy.DesignConcurrent
	if _, err := Resolve(policy.Policy{Experiments: []policy.Experiment{r}}, policy.UnitCycle, "1"); !errors.Is(err, ErrNoAllocation) {
		t.Fatalf("got %v, want ErrNoAllocation for a row with no weights", err)
	}
}
