package inboxmover

import (
	"errors"
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestCheckUnnamedHubFiles_ShadowKeepsTheItemAndRaisesTheSignal(t *testing.T) {
	t.Parallel()
	rc := newRecordingCenter()
	err := CheckUnnamedHubFiles(inboxbatch.Item{ID: "hub-shadow", Files: []string{"go/cmd/evolve"}}, policy.InboxHubFilesShadow, rc.c)
	rc.c.Flush()
	if err != nil {
		t.Fatalf("shadow refused the item: %v", err)
	}
	if len(rc.events) != 1 || rc.events[0].Code != CodeHubFilesUnnamed || rc.events[0].Fields["stage"] != "shadow" {
		t.Fatalf("events = %+v, want one %s with stage=shadow", rc.events, CodeHubFilesUnnamed)
	}
}

func TestCheckUnnamedHubFiles_EnforceRefusesWithATypedErrorNamingEveryHub(t *testing.T) {
	t.Parallel()
	rc := newRecordingCenter()
	item := inboxbatch.Item{ID: "hub-enforce", Files: []string{"go/cmd/evolve", "go/internal/core/", "go/internal/inboxfile/inboxfile.go"}}
	err := CheckUnnamedHubFiles(item, policy.InboxHubFilesEnforce, rc.c)
	rc.c.Flush()
	if !errors.Is(err, ErrHubFilesUnnamed) {
		t.Fatalf("err = %v, want ErrHubFilesUnnamed", err)
	}
	var typed *HubFilesUnnamedError
	if !errors.As(err, &typed) || typed.ItemID != "hub-enforce" || !slices.Equal(typed.Hubs, []string{"go/cmd/evolve", "go/internal/core"}) {
		t.Fatalf("typed = %+v, want item hub-enforce with both hubs", typed)
	}
	if len(rc.events) != 2 || rc.events[0].Fields["stage"] != "enforce" {
		t.Fatalf("events = %+v, want one signal per hub with stage=enforce", rc.events)
	}
}

func TestCheckUnnamedHubFiles_EnforceAcceptsAnItemThatNamesItsFiles(t *testing.T) {
	t.Parallel()
	rc := newRecordingCenter()
	item := inboxbatch.Item{ID: "named", Files: []string{"go/cmd/evolve/cmd_inbox.go", "go/internal/core/statemachine.go"}}
	if err := CheckUnnamedHubFiles(item, policy.InboxHubFilesEnforce, rc.c); err != nil {
		t.Fatalf("enforce refused a named item: %v", err)
	}
	rc.c.Flush()
	if len(rc.events) != 0 {
		t.Fatalf("events = %+v, want none", rc.events)
	}
}

func TestCheckUnnamedHubFiles_OffNeitherRefusesNorSignals(t *testing.T) {
	t.Parallel()
	rc := newRecordingCenter()
	if err := CheckUnnamedHubFiles(inboxbatch.Item{ID: "off", Files: []string{"go/cmd/evolve"}}, policy.InboxHubFilesOff, rc.c); err != nil {
		t.Fatalf("off refused: %v", err)
	}
	rc.c.Flush()
	if len(rc.events) != 0 {
		t.Fatalf("events = %+v, want none at off", rc.events)
	}
}

func TestCheckUnnamedHubFiles_EnforceStillRefusesWithoutASignalCenter(t *testing.T) {
	t.Parallel()
	err := CheckUnnamedHubFiles(inboxbatch.Item{ID: "nil", Files: []string{"go/cmd/evolve"}}, policy.InboxHubFilesEnforce, (*signalcenter.Center)(nil))
	if !errors.Is(err, ErrHubFilesUnnamed) {
		t.Fatalf("err = %v, want ErrHubFilesUnnamed", err)
	}
}

func TestHubFilesUnnamedError_UnwrapsToTheSentinelAndNamesItsItemAndHubs(t *testing.T) {
	t.Parallel()
	refusal := &HubFilesUnnamedError{ItemID: "x", Hubs: []string{"go/cmd/evolve"}}
	if !errors.Is(refusal, ErrHubFilesUnnamed) || refusal.Unwrap() != ErrHubFilesUnnamed {
		t.Fatalf("Unwrap() = %v, want ErrHubFilesUnnamed", refusal.Unwrap())
	}
	otherItem := &HubFilesUnnamedError{ItemID: "y", Hubs: refusal.Hubs}
	otherHub := &HubFilesUnnamedError{ItemID: "x", Hubs: []string{"go/internal/core"}}
	if refusal.Error() == otherItem.Error() || refusal.Error() == otherHub.Error() {
		t.Fatalf("the refusal must name its item and its hubs: %v", refusal)
	}
}
