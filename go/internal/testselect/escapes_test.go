package testselect

import (
	"reflect"
	"strings"
	"testing"
)

const escModule = "ex.com/m"

func escSelection() Selection {
	return Selection{Packages: []Package{
		{Path: "in", Reasons: []string{ReasonChanged}},
		{Path: "r", Reasons: []string{ReasonReader}, Tests: []string{"TestA"}},
		{Path: "c", Reasons: []string{ReasonImporter}},
	}}
}

func TestEscapes_ARedOutsideTheSelectionIsAnEscapeThatNamesItsPackageAndItsTest(t *testing.T) {
	t.Parallel()
	reds := Reds{
		Packages: []string{"ex.com/m/in", "ex.com/m/out", "ex.com/m/broken"},
		Keys:     []Key{{"ex.com/m/in", "TestIn"}, {"ex.com/m/out", "TestOut"}},
	}

	got, unnamed := Escapes(escSelection(), escModule, reds)

	want := []Escape{{Package: "broken"}, {Package: "out", Tests: []string{"TestOut"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("escapes = %+v, want %+v: a build-failed package has no test, a held package is no escape", got, want)
	}
	if unnamed {
		t.Error("unnamed = true, want false: each red names its package")
	}
}

func TestEscapes_ARedTestOutsideTheNamesOfAByNameMemberIsAnEscapeAndAHeldOneIsNot(t *testing.T) {
	t.Parallel()
	reds := Reds{
		Packages: []string{"ex.com/m/r"},
		Keys:     []Key{{"ex.com/m/r", "TestB"}},
	}

	got, _ := Escapes(escSelection(), escModule, reds)

	if want := []Escape{{Package: "r", Tests: []string{"TestB"}}}; !reflect.DeepEqual(got, want) {
		t.Errorf("escapes = %+v, want %+v", got, want)
	}
	held := Reds{Packages: []string{"ex.com/m/r"}, Keys: []Key{{"ex.com/m/r", "TestA"}}}
	if got, _ := Escapes(escSelection(), escModule, held); len(got) != 0 {
		t.Errorf("a red of a named test = %+v, want no escape", got)
	}
}

func TestEscapes_ARedTestOfAWholePackageMemberIsNoEscape(t *testing.T) {
	t.Parallel()
	reds := Reds{Packages: []string{"ex.com/m/c"}, Keys: []Key{{"ex.com/m/c", "TestAny"}}}

	if got, _ := Escapes(escSelection(), escModule, reds); len(got) != 0 {
		t.Errorf("escapes = %+v, want none: c runs as a whole package", got)
	}
}

func TestEscapes_AFailedGateWithNoPackageAndNoKeyIsUnnamed(t *testing.T) {
	t.Parallel()

	_, unnamed := Escapes(escSelection(), escModule, Reds{})
	_, copied := Escapes(escSelection(), escModule, Reds{Unnamed: true})

	if !unnamed {
		t.Error("a failed gate with no name gave unnamed = false, want true")
	}
	if !copied {
		t.Error("Reds.Unnamed was not carried over")
	}
}

func TestEscapes_AWholeSelectionHoldsEachRed(t *testing.T) {
	t.Parallel()
	reds := Reds{Packages: []string{"ex.com/m/out"}, Keys: []Key{{"ex.com/m/out", "TestOut"}}}

	if got, _ := Escapes(Selection{Whole: true, Cause: CauseModule}, escModule, reds); len(got) != 0 {
		t.Errorf("escapes = %+v, want none from a whole selection", got)
	}
}

func TestEscapes_ARedKeyWithNoListedPackageStillCountsAndAForeignPackageKeepsItsPath(t *testing.T) {
	t.Parallel()
	reds := Reds{Packages: []string{"other.org/x"}, Keys: []Key{{"ex.com/m/out", "TestOut"}}}

	got, _ := Escapes(escSelection(), escModule, reds)

	want := []Escape{{Package: "other.org/x"}, {Package: "out", Tests: []string{"TestOut"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("escapes = %+v, want %+v", got, want)
	}
}

func TestClosureGap_ListsTheImportersThatTheComposedScopeDoesNotKeep(t *testing.T) {
	t.Parallel()
	sel := Selection{Packages: []Package{
		{Path: "a", Reasons: []string{ReasonChanged}},
		{Path: "b", Reasons: []string{ReasonImporter}},
		{Path: "c", Reasons: []string{ReasonImporter, ReasonReader}},
	}}
	keeps := func(entries []string) []string {
		var kept []string
		for _, e := range entries {
			if strings.HasSuffix(e, "/b") {
				kept = append(kept, e)
			}
		}
		return kept
	}

	if got, want := ClosureGap(sel, keeps), []string{"c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("gap = %v, want %v", got, want)
	}
}

func TestCounts_TalliesEachReason(t *testing.T) {
	t.Parallel()
	sel := Selection{Packages: []Package{
		{Path: "a", Reasons: []string{ReasonChanged, ReasonPack}},
		{Path: "b", Reasons: []string{ReasonImporter}},
	}}

	want := map[string]int{ReasonChanged: 1, ReasonImporter: 1, ReasonReader: 0, ReasonPack: 1}
	if got := Counts(sel); !reflect.DeepEqual(got, want) {
		t.Errorf("counts = %v, want %v", got, want)
	}
}
