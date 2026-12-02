package inboxbatch

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestItem_InterfaceRoundTripsAndAnItemWithNoFieldReadsAsEmpty(t *testing.T) {
	t.Parallel()
	var with Item
	if err := json.Unmarshal([]byte(`{"id":"a","interface":["go:internal/x.Y","cli:evolve z"]}`), &with); err != nil {
		t.Fatal(err)
	}
	if want := []string{"go:internal/x.Y", "cli:evolve z"}; !reflect.DeepEqual(with.Interface, want) {
		t.Errorf("Interface = %v, want %v", with.Interface, want)
	}
	out, err := json.Marshal(with)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"interface":["go:internal/x.Y","cli:evolve z"]`) {
		t.Errorf("marshalled item = %s, want the interface list kept", out)
	}
	var without Item
	if err := json.Unmarshal([]byte(`{"id":"b"}`), &without); err != nil {
		t.Fatal(err)
	}
	if len(without.Interface) != 0 {
		t.Errorf("Interface = %v, want empty", without.Interface)
	}
	empty, _ := json.Marshal(without)
	if strings.Contains(string(empty), "interface") {
		t.Errorf("marshalled item = %s, want no interface key when it is empty", empty)
	}
}

func TestRoleOf_InterfaceIsACuratedList(t *testing.T) {
	t.Parallel()
	role := RoleOf("interface")
	if role.Owner != CuratorOwned || role.Shape != ListValue {
		t.Errorf("RoleOf(interface) = %+v, want a curator-owned list", role)
	}
}

func writeScanItem(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanOpenAndClaimed_ReturnsTheOpenItemsThenTheClaimsOfOneCycle(t *testing.T) {
	t.Parallel()
	inbox := t.TempDir()
	writeScanItem(t, inbox, "open.json", `{"id":"open-item"}`)
	writeScanItem(t, ProcessingCycleDir(inbox, 7), "claimed.json", `{"id":"claimed-item"}`)
	writeScanItem(t, ProcessingCycleDir(inbox, 8), "other.json", `{"id":"other-cycle"}`)
	scan, err := ScanOpenAndClaimed(inbox, 7)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, it := range scan.Items {
		ids = append(ids, it.ID)
	}
	if want := []string{"open-item", "claimed-item"}; !reflect.DeepEqual(ids, want) {
		t.Errorf("ids = %v, want %v", ids, want)
	}
}

func TestScanOpenAndClaimed_KeepsTheWarningsOfBothDirectories(t *testing.T) {
	t.Parallel()
	inbox := t.TempDir()
	writeScanItem(t, inbox, "broken.json", `{not json`)
	writeScanItem(t, ProcessingCycleDir(inbox, 3), "broken.json", `{also not json`)
	scan, err := ScanOpenAndClaimed(inbox, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.Warnings) != 2 || !scan.HasUnreadable() {
		t.Errorf("warnings = %v, want one for each directory", scan.Warnings)
	}
}

func TestScanOpenAndClaimed_AnInboxThatIsNotADirectoryIsAnError(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "inbox")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanOpenAndClaimed(file, 1); !errors.Is(err, ErrLoadInbox) || errors.Is(err, ErrLoadClaimedInbox) {
		t.Errorf("err = %v, want only a load inbox error", err)
	}
	inbox := t.TempDir()
	claimDir := ProcessingCycleDir(inbox, 1)
	writeScanItem(t, filepath.Dir(claimDir), filepath.Base(claimDir), "x")
	if _, err := ScanOpenAndClaimed(inbox, 1); !errors.Is(err, ErrLoadClaimedInbox) || errors.Is(err, ErrLoadInbox) {
		t.Errorf("err = %v, want only a load claimed inbox error", err)
	}
}
