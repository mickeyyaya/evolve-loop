package core

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainstop"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const floorHead = "7e3fd9f188f7cc3805b456b7c7c9a599fda30fd2"

func floorKey(tier string) baseattr.Key { return baseattr.Key{Package: FloorPackage, Test: tier} }

func redRecord(tier string, keys ...baseattr.Key) integration.VerdictRecord {
	return integration.VerdictRecord{Commit: floorHead, Verdict: integration.Red, Red: []string{tier}, Keys: keys}
}

func TestUnprovableKeyIsAFloorKeyOrACIKeyAndNeverALaneKey(t *testing.T) {
	t.Parallel()
	cases := []struct {
		key                         baseattr.Key
		floor, ci, unprovable, lane bool
	}{
		{floorKey("vet"), true, false, true, false},
		{baseattr.Key{Package: CIPackage, Test: "build"}, false, true, true, false},
		{baseattr.Key{Package: "p", Test: "TestA"}, false, false, false, true},
	}
	for _, c := range cases {
		if IsFloorKey(c.key) != c.floor || IsCIKey(c.key) != c.ci || IsUnprovableKey(c.key) != c.unprovable {
			t.Errorf("%v: floor=%v ci=%v unprovable=%v; want %v %v %v", c.key, IsFloorKey(c.key), IsCIKey(c.key), IsUnprovableKey(c.key), c.floor, c.ci, c.unprovable)
		}
	}
}

func TestStopUnprovableKeysAndOnlyCountBothPackages(t *testing.T) {
	t.Parallel()
	ci := baseattr.Key{Package: CIPackage, Test: "X"}
	lane := baseattr.Key{Package: "p", Test: "TestA"}
	stop := mainstop.Stop{Keys: []baseattr.Key{lane, floorKey("vet"), ci}, MainSHA: floorHead}

	if got := StopUnprovableKeys(stop); !slices.Equal(got, []baseattr.Key{floorKey("vet"), ci}) {
		t.Errorf("StopUnprovableKeys = %v, want the floor key and the CI key", got)
	}
	if StopUnprovableOnly(stop) {
		t.Error("a stop with a lane key is not unprovable only")
	}
	if StopUnprovableOnly(mainstop.Stop{}) {
		t.Error("a stop that holds nothing is not unprovable only")
	}
	stop.Keys = []baseattr.Key{floorKey("vet"), ci}
	if !StopUnprovableOnly(stop) {
		t.Error("a stop of a floor key and a CI key is unprovable only")
	}
	if StopCIOnly(stop) {
		t.Error("StopCIOnly must stay false for a stop that holds a floor key (D4)")
	}
	if got := StopCIKeys(stop); !slices.Equal(got, []baseattr.Key{ci}) {
		t.Errorf("StopCIKeys = %v, want only the origin-main-ci key, so a green GitHub main never releases a floor key", got)
	}
}

func TestUnprovableKeysStayRedRunsNoFloorKey(t *testing.T) {
	t.Parallel()
	ci := baseattr.Key{Package: CIPackage, Test: "X"}
	lane := baseattr.Key{Package: "p", Test: "TestA"}
	var ran []baseattr.Key
	wrapped := UnprovableKeysStayRed(func(_ context.Context, _ string, reds baseattr.Reds) ([]baseattr.Key, error) {
		ran = append(ran, reds.Keys...)
		return nil, nil
	})

	red, err := wrapped(context.Background(), "rev", baseattr.Reds{Keys: []baseattr.Key{lane, floorKey("vet"), ci}})

	if err != nil || !slices.Equal(ran, []baseattr.Key{lane}) {
		t.Fatalf("the run got %v, %v; want only %v", ran, err, lane)
	}
	if !slices.Contains(red, floorKey("vet")) || !slices.Contains(red, ci) || len(red) != 2 {
		t.Errorf("red = %v; want the floor key and the CI key to stay red", red)
	}
}

func TestOpenMainFloorRedStopHoldsTheFloorKeyAndEachPackageKey(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	pkgKey := baseattr.Key{Package: "p", Test: "TestX"}

	opened, err := OpenMainFloorRedStop(root, redRecord("cover-changed", pkgKey))

	if !opened || err != nil {
		t.Fatalf("opened = %v, err = %v", opened, err)
	}
	stop, found, err := mainstop.Read(filepath.Join(root, ".evolve"))
	if err != nil || !found || !stop.Holds() || stop.MainSHA != floorHead {
		t.Fatalf("stop = %+v, %v, %v; want a held stop at the head", stop, found, err)
	}
	if !slices.Equal(stop.Keys, []baseattr.Key{floorKey("cover-changed"), pkgKey}) {
		t.Errorf("keys = %v; want the floor key of the red tier then the package key", stop.Keys)
	}
}

func TestOpenMainFloorRedStopOfAVetTierWithNoTestLineHoldsOnlyTheFloorKey(t *testing.T) {
	t.Parallel()
	root := t.TempDir()

	if _, err := OpenMainFloorRedStop(root, redRecord("vet")); err != nil {
		t.Fatal(err)
	}

	stop, _, _ := mainstop.Read(filepath.Join(root, ".evolve"))
	if !slices.Equal(stop.Keys, []baseattr.Key{floorKey("vet")}) {
		t.Errorf("keys = %v; want local-floor.vet alone, so a red vet tier still opens a stop", stop.Keys)
	}
}

func TestOpenMainFloorRedStopReportsOpenedOnlyWhenNoStopHeld(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if _, err := OpenMainFloorRedStop(root, redRecord("vet")); err != nil {
		t.Fatal(err)
	}

	opened, err := OpenMainFloorRedStop(root, redRecord("cover-strict"))

	if opened || err != nil {
		t.Fatalf("opened = %v, err = %v; want no second open signal while a stop holds", opened, err)
	}
	stop, _, _ := mainstop.Read(filepath.Join(root, ".evolve"))
	if !slices.Contains(stop.Keys, floorKey("vet")) || !slices.Contains(stop.Keys, floorKey("cover-strict")) {
		t.Errorf("keys = %v; want both floor keys", stop.Keys)
	}
}

func TestFloorStopFixItemNamesTheLocalFloorAndRerunNotOriginMain(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if _, err := OpenMainCIRedStop(root, MainCIRed{Main: floorHead, Failed: []string{"build=failure"}}); err != nil {
		t.Fatal(err)
	}

	if _, err := OpenMainFloorRedStop(root, redRecord("vet")); err != nil {
		t.Fatal(err)
	}

	stop, _, _ := mainstop.Read(filepath.Join(root, ".evolve"))
	item := fixItemOf(stop)
	text := item.Summary + " " + item.Fix
	if !strings.Contains(text, "evolve integration rerun") || !strings.Contains(text, "local floor") || strings.Contains(text, "origin/main") {
		t.Errorf("fix item text = %q; want the local floor and evolve integration rerun, with no origin/main", text)
	}
	if raw, err := json.Marshal(item); err != nil || len(raw) == 0 {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, ".evolve", "inbox")); err != nil {
		t.Errorf("no inbox: %v", err)
	}
}

func TestFloorRedKeysPutTheFloorKeyOfEachRedTierBeforeThePackageKeys(t *testing.T) {
	t.Parallel()
	pkgKey := baseattr.Key{Package: "p", Test: "TestX"}

	got := FloorRedKeys(redRecord("cover-strict", pkgKey))

	if !slices.Equal(got, []baseattr.Key{floorKey("cover-strict"), pkgKey}) {
		t.Errorf("FloorRedKeys = %v", got)
	}
	if len(FloorRedKeys(integration.VerdictRecord{Verdict: integration.Green})) != 0 {
		t.Error("a green record has no floor key")
	}
}

func TestFloorRedIncidentNamesTheKeysAndTheFixItem(t *testing.T) {
	t.Parallel()
	e := FloorRedIncident(redRecord("vet"), "step", nil)

	if e.Code != CodeMainFloorRed || e.Fields["main"] != floorHead || e.Fields["keys"] != "local-floor.vet" || e.Fields["fix_item"] != mainstop.FixItemID(floorHead) || e.Fields["fix_item_error"] != "" {
		t.Errorf("event = %+v", e)
	}
	if strings.Contains(e.Reason, "origin/main") {
		t.Errorf("reason %q names origin/main", e.Reason)
	}
	if e.Severity != signalcenter.SeverityWarn {
		t.Errorf("severity = %v, want warn when the fix item is in the inbox", e.Severity)
	}
}

func TestFloorRedIncidentEscalatesWhenTheFixItemIsNotInTheInbox(t *testing.T) {
	t.Parallel()
	const reason = "inbox is read-only"
	fileErr := errors.New(reason)

	e := FloorRedIncident(redRecord("vet"), "step", fileErr)

	if e.Severity != signalcenter.SeverityIncident {
		t.Errorf("severity = %v, want incident: a stop with no fix item in the inbox has no owner", e.Severity)
	}
	if e.Fields["fix_item_error"] != reason || !strings.Contains(e.Reason, reason) || !strings.Contains(e.Reason, "files it again") {
		t.Errorf("event = %+v; want the error in the field and in the reason", e)
	}
}
