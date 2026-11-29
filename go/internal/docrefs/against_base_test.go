package docrefs

import (
	"encoding/json"
	"errors"
	"io/fs"
	"testing"
)

func reader(files map[string]string) func(string) ([]byte, error) {
	return func(rel string) ([]byte, error) {
		if body, ok := files[rel]; ok {
			return []byte(body), nil
		}
		return nil, fs.ErrNotExist
	}
}

func TestCheckAgainstBase_RefusesARowThatTheBaseDidNotHold(t *testing.T) {
	t.Parallel()
	path := "go/" + BaselineRelPath
	base := reader(map[string]string{path: `{"a.md":["x"],"b.md":["y"]}`})
	disk := reader(map[string]string{path: `{"a.md":["x","new"],"c.md":["z"]}`})

	got, err := CheckAgainstBase("go/", base, disk)
	if err != nil {
		t.Fatal(err)
	}
	want := "a.md: baseline row new is not in the baseline at the base; a baseline only shrinks, so fix the cite\n" +
		"c.md: baseline row z is not in the baseline at the base; a baseline only shrinks, so fix the cite"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestCheckAgainstBase_AShrinkOrANewBaselineIsSilent(t *testing.T) {
	t.Parallel()
	path := "go/" + BaselineRelPath
	base := reader(map[string]string{path: `{"a.md":["x","y"]}`})
	disk := reader(map[string]string{path: `{"a.md":["x"]}`})
	if got, err := CheckAgainstBase("go/", base, disk); err != nil || got != "" {
		t.Errorf("a shrink: %q %v", got, err)
	}
	if got, err := CheckAgainstBase("go/", reader(nil), disk); err != nil || got != "" {
		t.Errorf("a base with no baseline: %q %v", got, err)
	}
}

func TestCheckAgainstBase_ReportsEachUnreadableSide(t *testing.T) {
	t.Parallel()
	path := "go/" + BaselineRelPath
	good := reader(map[string]string{path: `{}`})
	bad := reader(map[string]string{path: `[`})
	boom := errors.New("boom")
	failing := func(string) ([]byte, error) { return nil, boom }
	if _, err := CheckAgainstBase("go/", failing, good); !errors.Is(err, boom) {
		t.Errorf("a base read error: %v", err)
	}
	var syntax *json.SyntaxError
	if _, err := CheckAgainstBase("go/", bad, good); !errors.As(err, &syntax) {
		t.Errorf("a base parse error: %v", err)
	}
	if _, err := CheckAgainstBase("go/", good, reader(nil)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a disk read error: %v", err)
	}
	if _, err := CheckAgainstBase("go/", good, bad); err == nil {
		t.Error("a disk parse error must fail")
	}
}
