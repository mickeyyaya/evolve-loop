package policy

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

func experimentRow(id string, mutate func(*Experiment)) Experiment {
	row := Experiment{
		ID:     id,
		Class:  "A",
		Design: DesignConcurrent,
		Unit:   UnitCycle,
		Variants: []ExperimentVariant{
			{Name: "control", Policy: map[string]any{"cover_changed.single_run": "off"}},
			{Name: "treatment", Policy: map[string]any{"cover_changed.single_run": "enforce"}},
		},
		Allocation: []int{50, 50},
		Primary:    ExperimentMetric{Metric: "cycle_ms", Layer: "L2", Better: "lower"},
		DeltaMin:   0.8,
		MaxN:       40,
		Looks:      []int{10, 20, 30, 40},
	}
	if mutate != nil {
		mutate(&row)
	}
	return row
}

func writeExperimentsPolicy(t *testing.T, dir string, rows ...Experiment) string {
	t.Helper()
	raw, err := json.Marshal(Policy{Experiments: rows})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	path := filepath.Join(dir, "policy.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return path
}

func TestExperimentsTable_AVariantKeyMustBeARegisteredPolicyKey(t *testing.T) {
	for _, key := range []string{"no_such_block.stage", "cover_changed.no_such_field", "cover_changed.single_run.deeper"} {
		row := experimentRow("bad-key", func(e *Experiment) { e.Variants[0].Policy = map[string]any{key: "x"} })
		_, err := Load(writeExperimentsPolicy(t, t.TempDir(), row))
		if !errors.Is(err, ErrExperimentsTable) {
			t.Fatalf("key %q: got %v, want ErrExperimentsTable", key, err)
		}
	}
	p, err := Load(writeExperimentsPolicy(t, t.TempDir(), experimentRow("good-key", nil)))
	if err != nil || len(p.Experiments) != 1 {
		t.Fatalf("a registered key must load: %v %d", err, len(p.Experiments))
	}
}

func TestExperimentsTable_TwoLiveExperimentsCannotSetOneKey(t *testing.T) {
	first := experimentRow("first", nil)
	second := experimentRow("second", nil)
	_, err := Load(writeExperimentsPolicy(t, t.TempDir(), first, second))
	if !errors.Is(err, ErrExperimentsTable) {
		t.Fatalf("got %v, want ErrExperimentsTable", err)
	}
	other := experimentRow("second", func(e *Experiment) {
		e.Variants[0].Policy = map[string]any{"cover_changed.stage": "off"}
		e.Variants[1].Policy = map[string]any{"cover_changed.stage": "enforce"}
	})
	if _, err := Load(writeExperimentsPolicy(t, t.TempDir(), first, other)); err != nil {
		t.Fatalf("two rows on two keys must load: %v", err)
	}
	if _, err := Load(writeExperimentsPolicy(t, t.TempDir(), first, first)); !errors.Is(err, ErrExperimentsTable) {
		t.Fatalf("a repeated id must be refused: %v", err)
	}
}

func TestExperimentsTable_AKeyThatContainsAnotherKeyIsRefused(t *testing.T) {
	block := func(id string) Experiment {
		return experimentRow(id, func(e *Experiment) {
			e.Variants[0].Policy = map[string]any{"cover_changed": map[string]any{"stage": "off"}}
			e.Variants[1].Policy = map[string]any{"cover_changed": map[string]any{"stage": "enforce"}}
		})
	}
	leaf := experimentRow("leaf", func(e *Experiment) {
		e.Variants[0].Policy = map[string]any{"cover_changed.stage": "off"}
		e.Variants[1].Policy = map[string]any{"cover_changed.stage": "enforce"}
	})
	if _, err := Load(writeExperimentsPolicy(t, t.TempDir(), block("block"), leaf)); !errors.Is(err, ErrExperimentsTable) {
		t.Fatalf("a block key and a leaf key of two rows: got %v, want ErrExperimentsTable", err)
	}
	if _, err := Load(writeExperimentsPolicy(t, t.TempDir(), leaf, block("block"))); !errors.Is(err, ErrExperimentsTable) {
		t.Fatalf("the same pair in the other order: got %v, want ErrExperimentsTable", err)
	}
	both := experimentRow("both", func(e *Experiment) {
		e.Variants[0].Policy = map[string]any{"cover_changed": map[string]any{"stage": "off"}, "cover_changed.single_run": "off"}
	})
	if _, err := Load(writeExperimentsPolicy(t, t.TempDir(), both)); !errors.Is(err, ErrExperimentsTable) {
		t.Fatalf("a block key and a leaf key of one variant: got %v, want ErrExperimentsTable", err)
	}
}

func TestExperimentsTable_AKeyThatOnlyStartsLikeAnotherKeyIsAccepted(t *testing.T) {
	first := experimentRow("first", func(e *Experiment) {
		e.Variants[0].Policy = map[string]any{"pins.build": map[string]any{"model": "a"}}
		e.Variants[1].Policy = map[string]any{"pins.build": map[string]any{"model": "b"}}
	})
	second := experimentRow("second", func(e *Experiment) {
		e.Variants[0].Policy = map[string]any{"pins.build2": map[string]any{"model": "a"}}
		e.Variants[1].Policy = map[string]any{"pins.build2": map[string]any{"model": "b"}}
	})
	if _, err := Load(writeExperimentsPolicy(t, t.TempDir(), first, second)); err != nil {
		t.Fatalf("pins.build and pins.build2 do not overlap: %v", err)
	}
}

func TestExperimentsTable_TheExperimentsKeyIsNotAVariantKey(t *testing.T) {
	row := experimentRow("self", func(e *Experiment) { e.Variants[0].Policy = map[string]any{"experiments": []any{}} })
	if _, err := Load(writeExperimentsPolicy(t, t.TempDir(), row)); !errors.Is(err, ErrExperimentsTable) {
		t.Fatalf("got %v, want ErrExperimentsTable", err)
	}
}

func TestExperimentsTable_AnAnalysisFieldIsFrozenAfterTheFirstUnit(t *testing.T) {
	dir := t.TempDir()
	row := experimentRow("frozen", nil)
	path := writeExperimentsPolicy(t, dir, row)
	if _, err := Load(path); err != nil {
		t.Fatalf("before the first unit every field may change: %v", err)
	}
	if err := RegisterExperiments(path, []Experiment{row}); err != nil {
		t.Fatalf("register: %v", err)
	}
	analysis := map[string]func(*Experiment){
		"primary":    func(e *Experiment) { e.Primary.Metric = "other_ms" },
		"delta_min":  func(e *Experiment) { e.DeltaMin = 0.7 },
		"delta_ni":   func(e *Experiment) { margin := 0.1; e.DeltaNI = &margin },
		"guardrails": func(e *Experiment) { e.Guardrails = []ExperimentGuardrail{{Metric: "fails", DeltaNI: 0}} },
		"max_n":      func(e *Experiment) { e.MaxN = 80 },
		"looks":      func(e *Experiment) { e.Looks = []int{20, 40} },
	}
	for name, mutate := range analysis {
		changed := experimentRow("frozen", mutate)
		_, err := Load(writeExperimentsPolicy(t, t.TempDir(), changed))
		if err != nil {
			t.Fatalf("a policy in another dir has no registry: %s: %v", name, err)
		}
		_, err = Load(writeExperimentsPolicy(t, dir, changed))
		if !errors.Is(err, ErrAnalysisFrozen) {
			t.Fatalf("%s: got %v, want ErrAnalysisFrozen", name, err)
		}
	}
	free := map[string]func(*Experiment){
		"warmup":         func(e *Experiment) { e.Warmup = 3 },
		"allocation":     func(e *Experiment) { e.Allocation = []int{30, 70} },
		"strata":         func(e *Experiment) { e.Strata = []string{"size"} },
		"explicit_dflt":  func(e *Experiment) { margin := e.DeltaMin; e.DeltaNI = &margin },
		"harness_figure": func(e *Experiment) { e.HarnessVersion = 2 },
	}
	for name, mutate := range free {
		if _, err := Load(writeExperimentsPolicy(t, dir, experimentRow("frozen", mutate))); err != nil {
			t.Fatalf("%s is not an analysis field: %v", name, err)
		}
	}
}

func TestExperimentsTable_ParallelRegistrationsKeepEveryRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	const cycles = 40
	var wg sync.WaitGroup
	errs := make(chan error, cycles)
	for i := range cycles {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- RegisterExperiments(path, []Experiment{experimentRow(fmt.Sprintf("row-%02d", i), nil)})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("register: %v", err)
		}
	}
	registry, err := readExperimentRegistry(path)
	if err != nil || len(registry) != cycles {
		t.Fatalf("registry holds %d rows (%v), want all %d: a parallel registration dropped a row, which then is not frozen", len(registry), err, cycles)
	}
}

func TestExperimentsTable_ARowAbsentFromTheInputStaysRegistered(t *testing.T) {
	dir := t.TempDir()
	row := experimentRow("kept", nil)
	path := writeExperimentsPolicy(t, dir, row)
	if err := RegisterExperiments(path, []Experiment{row}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := RegisterExperiments(path, nil); err != nil {
		t.Fatalf("register with no rows: %v", err)
	}
	other := experimentRow("other", func(e *Experiment) {
		e.Variants[0].Policy = map[string]any{"cover_changed.stage": "off"}
		e.Variants[1].Policy = map[string]any{"cover_changed.stage": "enforce"}
	})
	if err := RegisterExperiments(path, []Experiment{other}); err != nil {
		t.Fatalf("register another row: %v", err)
	}
	again := experimentRow("kept", func(e *Experiment) { e.DeltaMin = 0.5 })
	if _, err := Load(writeExperimentsPolicy(t, dir, again)); !errors.Is(err, ErrAnalysisFrozen) {
		t.Fatalf("a row that was absent from one input is still frozen: got %v, want ErrAnalysisFrozen", err)
	}
	changedOther := experimentRow("other", func(e *Experiment) { e.MaxN = 5 })
	if err := RegisterExperiments(path, []Experiment{changedOther}); !errors.Is(err, ErrAnalysisFrozen) {
		t.Fatalf("a row added later is frozen too: got %v", err)
	}
}

func TestExperimentsTable_AFailedLoadCannotUnfreezeARow(t *testing.T) {
	dir := t.TempDir()
	row := experimentRow("probe", nil)
	path := writeExperimentsPolicy(t, dir, row)
	if err := RegisterExperiments(path, []Experiment{row}); err != nil {
		t.Fatalf("register: %v", err)
	}
	changed := experimentRow("probe", func(e *Experiment) { e.MaxN = 80 })
	path = writeExperimentsPolicy(t, dir, changed)
	if _, err := Load(path); !errors.Is(err, ErrAnalysisFrozen) {
		t.Fatalf("load of the changed row: got %v, want ErrAnalysisFrozen", err)
	}
	fallback := Policy{}
	if err := RegisterExperiments(path, fallback.Experiments); err != nil {
		t.Fatalf("register with the rows of the fallback policy: %v", err)
	}
	if _, err := Load(path); !errors.Is(err, ErrAnalysisFrozen) {
		t.Fatalf("the next load after a failed one: got %v, want ErrAnalysisFrozen", err)
	}
}

func TestExperimentsTable_ARegistrationThatChangesNothingWritesNothing(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a root user can write to a read-only directory")
	}
	dir := t.TempDir()
	row := experimentRow("same", nil)
	path := writeExperimentsPolicy(t, dir, row)
	if err := RegisterExperiments(path, []Experiment{row}); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := RegisterExperiments(path, []Experiment{row}); err != nil {
		t.Fatalf("the same row registers again with no write: %v", err)
	}
	if err := RegisterExperiments(path, nil); err != nil {
		t.Fatalf("no rows registers with no write: %v", err)
	}
}

func TestExperimentsTable_APolicyWithNoRowsDoesNotReadTheRegistry(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ExperimentRegistryFile), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(writeExperimentsPolicy(t, dir)); err != nil {
		t.Fatalf("a policy with no experiments must load beside a malformed registry: %v", err)
	}
}

func TestExperimentsTable_TheFrozenErrorCarriesTheRowAndTheAnalysisFields(t *testing.T) {
	row := experimentRow("named", nil)
	hashes, err := analysisHashes([]Experiment{row})
	if err != nil {
		t.Fatal(err)
	}
	var frozen *FrozenRowError
	if err := frozenRow(map[string]string{"named": "other"}, hashes); !errors.As(err, &frozen) || !errors.Is(err, ErrAnalysisFrozen) {
		t.Fatalf("got %v, want a FrozenRowError that wraps ErrAnalysisFrozen", err)
	}
	if frozen.ID != "named" {
		t.Fatalf("row = %q, want named", frozen.ID)
	}
	raw, err := json.Marshal(row.analysisFields())
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	var want []string
	for key := range document {
		want = append(want, key)
	}
	slices.Sort(want)
	if got := slices.Sorted(slices.Values(frozen.Fields)); !slices.Equal(got, want) {
		t.Fatalf("fields = %v, want the keys of the analysis document %v", got, want)
	}
}

func TestExperimentsTable_ARegistrationNeverChangesForARunningRow(t *testing.T) {
	dir := t.TempDir()
	row := experimentRow("steady", nil)
	path := writeExperimentsPolicy(t, dir, row)
	if err := RegisterExperiments(path, []Experiment{row}); err != nil {
		t.Fatalf("register: %v", err)
	}
	changed := experimentRow("steady", func(e *Experiment) { e.MaxN = 99 })
	if err := RegisterExperiments(path, []Experiment{changed}); !errors.Is(err, ErrAnalysisFrozen) {
		t.Fatalf("a second registration must not replace the first: %v", err)
	}
	if err := RegisterExperiments(path, []Experiment{row}); err != nil {
		t.Fatalf("the same row registers again: %v", err)
	}
}

func TestExperimentsTable_ARegistryThatCannotBeReadFailsLoudly(t *testing.T) {
	dir := t.TempDir()
	path := writeExperimentsPolicy(t, dir, experimentRow("any", nil))
	if err := os.WriteFile(filepath.Join(dir, ExperimentRegistryFile), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); !errors.Is(err, ErrExperimentRegistry) {
		t.Fatalf("got %v, want ErrExperimentRegistry", err)
	}
	if err := RegisterExperiments(path, nil); err == nil {
		t.Fatal("register must fail on an unreadable registry")
	}
}

func TestExperimentsTable_ARegistryThatIsADirectoryFailsLoudly(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ExperimentRegistryFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(writeExperimentsPolicy(t, dir, experimentRow("any", nil))); !errors.Is(err, ErrExperimentRegistry) {
		t.Fatalf("got %v, want ErrExperimentRegistry", err)
	}
}

func TestExperimentsTable_ALockedRegistryThatCannotBeWrittenFailsLoudly(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a root user can write to a read-only directory")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "policy.json")
	if err := os.WriteFile(registryPath(path)+".lock", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	err := RegisterExperiments(path, []Experiment{experimentRow("x", nil)})

	if !errors.Is(err, ErrExperimentRegistry) {
		t.Fatalf("got %v, want ErrExperimentRegistry: the lock is held, the registry cannot be written", err)
	}
}

func TestExperimentsTable_ARegistryThatCannotBeWrittenFailsLoudly(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a root user can write to a read-only directory")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	err := RegisterExperiments(filepath.Join(dir, "policy.json"), []Experiment{experimentRow("x", nil)})
	if !errors.Is(err, ErrExperimentRegistry) {
		t.Fatalf("got %v, want ErrExperimentRegistry", err)
	}
}

func TestExperimentsTable_AnAnalysisFieldThatCannotBeHashedFailsLoudly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "policy.json")
	nan := experimentRow("nan", func(e *Experiment) { e.DeltaMin = math.NaN() })
	if err := RegisterExperiments(path, []Experiment{nan}); err == nil {
		t.Fatal("register must fail on a field that cannot be hashed")
	}
	if err := checkExperimentsFrozen(path, []Experiment{nan}); err == nil {
		t.Fatal("the frozen check must fail on a field that cannot be hashed")
	}
}

func TestExperimentsTable_APolicyWithNoRowsAndNoRegistryWritesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "policy.json")
	if err := RegisterExperiments(path, nil); err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ExperimentRegistryFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("no registry may be created for no rows: %v", err)
	}
}

func TestExperimentsTable_ADuetHasNoAllocationAndTheOthersSumTo100(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Experiment)
		ok     bool
	}{
		{"duet with no allocation", func(e *Experiment) { e.Design = DesignDuet; e.Allocation = nil }, true},
		{"duet with an allocation", func(e *Experiment) { e.Design = DesignDuet }, false},
		{"concurrent summing to 100", nil, true},
		{"concurrent summing to 99", func(e *Experiment) { e.Allocation = []int{50, 49} }, false},
		{"concurrent with no allocation", func(e *Experiment) { e.Allocation = nil }, false},
		{"concurrent with a negative weight", func(e *Experiment) { e.Allocation = []int{150, -50} }, false},
		{"three weights for two arms", func(e *Experiment) { e.Allocation = []int{50, 25, 25} }, false},
	}
	for _, c := range cases {
		_, err := Load(writeExperimentsPolicy(t, t.TempDir(), experimentRow("alloc", c.mutate)))
		if c.ok && err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !c.ok && !errors.Is(err, ErrExperimentsTable) {
			t.Fatalf("%s: got %v, want ErrExperimentsTable", c.name, err)
		}
	}
}

func TestExperimentsTable_TheOtherFieldsAreChecked(t *testing.T) {
	bad := map[string]func(*Experiment){
		"no id":            func(e *Experiment) { e.ID = "" },
		"bad class":        func(e *Experiment) { e.Class = "Z" },
		"bad design":       func(e *Experiment) { e.Design = "roulette" },
		"bad unit":         func(e *Experiment) { e.Unit = "week" },
		"five looks":       func(e *Experiment) { e.Looks = []int{1, 2, 3, 4, 5} },
		"one variant":      func(e *Experiment) { e.Variants = e.Variants[:1]; e.Allocation = []int{100} },
		"repeated variant": func(e *Experiment) { e.Variants[1].Name = "control" },
	}
	for name, mutate := range bad {
		if _, err := Load(writeExperimentsPolicy(t, t.TempDir(), experimentRow("other", mutate))); !errors.Is(err, ErrExperimentsTable) {
			t.Fatalf("%s: got %v, want ErrExperimentsTable", name, err)
		}
	}
}

func TestExperimentsTable_AnUnknownFieldOfARowIsRefused(t *testing.T) {
	raw := `{"experiments":[{"id":"x","class":"A","design":"concurrent","unit":"cycle","surprise":1}]}`
	if _, err := Parse([]byte(raw)); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("got %v, want ErrUnknownKey", err)
	}
}

func TestExperimentsTable_TheDefaultMarginIsTheMinimumEffect(t *testing.T) {
	row := experimentRow("margin", nil)
	if got := row.EffectiveDeltaNI(); got != 0.8 {
		t.Fatalf("default delta_ni = %v, want delta_min 0.8", got)
	}
	explicit := 0.25
	row.DeltaNI = &explicit
	if got := row.EffectiveDeltaNI(); got != 0.25 {
		t.Fatalf("explicit delta_ni = %v, want 0.25", got)
	}
}

func TestRegisteredKey_FollowsTheKeysTheStrictParserKnows(t *testing.T) {
	for key, want := range map[string]bool{
		"cover_changed.single_run":  true,
		"cover_changed":             true,
		"handoff.build-audit.stage": true,
		"handoff.build-audit.nope":  false,
		"pins.build.model":          true,
		"":                          false,
		"cover_changed.":            false,
		"unknown":                   false,
		"cover_changed.unknown":     false,
	} {
		if got := registeredKey(key); got != want {
			t.Fatalf("registeredKey(%q) = %v, want %v", key, got, want)
		}
	}
}
