package incidentkb_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

func TestRetro_ALaterRunMapsAnEventThatWasUnmappedBefore(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sources := waveFixtureSources()[:1]
	never := func(incidentkb.RetroEvent) (incidentkb.RetroMapping, bool) { return incidentkb.RetroMapping{}, false }
	first, err := incidentkb.CollectRetro(dir, retroWindow, sources, never)
	if err != nil || first.Unmapped != 5 {
		t.Fatalf("first run = %+v, %v, want 5 unmapped", first, err)
	}
	filed := func(incidentkb.RetroEvent) (incidentkb.RetroMapping, bool) {
		return incidentkb.RetroMapping{To: incidentkb.MapSessionLog, Ref: "2026-11-29-session-log#3"}, true
	}
	second, err := incidentkb.CollectRetro(dir, retroWindow, sources, filed)
	if err != nil || second.Mapped != 5 || second.Unmapped != 0 || len(second.Rows) != 5 {
		t.Fatalf("second run = %+v, %v, want 5 mapped through 5 rows", second, err)
	}
	if got := len(readLedgerLines(t, filepath.Join(dir, "scope.ndjson"))); got != 10 {
		t.Errorf("scope.ndjson has %d lines, want 5 first rows and 5 remap rows", got)
	}
	if got := len(readLedgerLines(t, filepath.Join(dir, "timeline.ndjson"))); got != 5 {
		t.Errorf("timeline.ndjson has %d lines, want the 5 events only once", got)
	}
	third, err := incidentkb.CollectRetro(dir, retroWindow, sources, never)
	if err != nil || third.Mapped != 5 {
		t.Errorf("a later run that can no longer map must keep the appended mapping, got %+v, %v", third, err)
	}
}

func TestRetro_AMappingNeedsItsRefOrAListedReason(t *testing.T) {
	t.Parallel()
	cases := map[string]incidentkb.RetroMapping{
		"record without a ref":     {To: incidentkb.MapRecord},
		"session-log without ref":  {To: incidentkb.MapSessionLog},
		"exclusion without reason": {To: incidentkb.MapExclusion},
		"unknown target":           {To: "somewhere", Ref: "x"},
	}
	for name, m := range cases {
		scope, err := incidentkb.CollectRetro(t.TempDir(), retroWindow, waveFixtureSources()[:1], func(incidentkb.RetroEvent) (incidentkb.RetroMapping, bool) { return m, true })
		if err != nil || scope.Unmapped != 5 {
			t.Errorf("%s: %+v, %v, want 5 unmapped", name, scope, err)
		}
	}
}

func TestRetro_EventsAtOneInstantKeepAStableOrderByID(t *testing.T) {
	t.Parallel()
	at := retroWindow.From.Add(time.Hour)
	src := fakeSource{name: "s", events: []incidentkb.RetroEvent{{ID: "s-b", Source: "s", Kind: "warn", At: at}, {ID: "s-a", Source: "s", Kind: "warn", At: at}}}
	scope, err := incidentkb.CollectRetro(t.TempDir(), retroWindow, []incidentkb.RetroSource{src}, mapEverythingToARecord)
	if err != nil || scope.Rows[0].Event != "s-a" || scope.Rows[1].Event != "s-b" {
		t.Errorf("rows = %+v, %v, want s-a before s-b", scope.Rows, err)
	}
}

func TestRetro_CollectFailsWhenTheLedgerDirectoryCannotBeUsed(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := incidentkb.CollectRetro(filepath.Join(file, "sub"), retroWindow, waveFixtureSources(), mapEverythingToARecord); err == nil {
		t.Error("CollectRetro under a plain file returned no error")
	}
	for _, blocked := range []string{"scope.ndjson", "timeline.ndjson"} {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, blocked), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := incidentkb.CollectRetro(dir, retroWindow, waveFixtureSources(), mapEverythingToARecord); err == nil {
			t.Errorf("CollectRetro with %s unreadable returned no error", blocked)
		}
	}
	readOnly := t.TempDir()
	if err := os.Chmod(readOnly, 0o555); err != nil {
		t.Fatal(err)
	}
	if _, err := incidentkb.CollectRetro(readOnly, retroWindow, waveFixtureSources(), mapEverythingToARecord); err == nil {
		t.Error("CollectRetro into a read-only directory returned no error")
	}
	missing := filepath.Join(t.TempDir(), "gone")
	if err := incidentkb.AppendRetroAmendment(missing, incidentkb.RetroTransition{From: "analyzed", To: "scoped", Amendment: true}, retroWindow.To); err == nil {
		t.Error("AppendRetroAmendment into a missing directory returned no error")
	}
}

func TestRetro_ACorruptLedgerStopsTheCollectorAndTheReader(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := incidentkb.CollectRetro(dir, retroWindow, waveFixtureSources(), mapEverythingToARecord); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "scope.ndjson")
	raw, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), "warn", "info", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := incidentkb.ReadRetroScope(dir); err == nil {
		t.Error("ReadRetroScope accepted a broken chain")
	}
	if _, err := incidentkb.CollectRetro(dir, retroWindow, waveFixtureSources(), mapEverythingToARecord); err == nil {
		t.Error("CollectRetro appended to a broken chain")
	}
	if err := os.WriteFile(path, []byte("not json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := incidentkb.VerifyRetroChain(path); err == nil {
		t.Error("VerifyRetroChain accepted a line that is not JSON")
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := incidentkb.VerifyRetroChain(path); err != nil {
		t.Errorf("an empty ledger is a valid chain, got %v", err)
	}
	if err := incidentkb.VerifyRetroChain(dir); err == nil {
		t.Error("VerifyRetroChain on a directory returned no error")
	}
}

func TestRetro_ParseAndCheckRefuseWhatIsNotARetrospective(t *testing.T) {
	t.Parallel()
	if _, err := incidentkb.ParseRetro([]byte("# no frontmatter\n")); err == nil {
		t.Error("ParseRetro accepted a document without frontmatter")
	}
	if probs := incidentkb.CheckRetroBytes("2026-11-29-x", []byte("# no frontmatter\n")); len(probs) != 1 {
		t.Errorf("CheckRetroBytes = %v, want one parse problem", probs)
	}
	for name, doc := range map[string]string{
		"window not a map":  "---\nschema: incident-retro/1\nwindow: 5\n---\n",
		"trigger not text":  "---\nschema: incident-retro/1\ntrigger: {kind: [a]}\n---\n",
		"scope not integer": "---\nschema: incident-retro/1\nscope: {events: many}\n---\n",
		"scope not a map":   "---\nschema: incident-retro/1\nscope: 5\n---\n",
		"wave not integer":  "---\nschema: incident-retro/1\nwave: many\n---\n",
	} {
		if _, err := incidentkb.ParseRetro([]byte(doc)); err == nil {
			t.Errorf("%s: ParseRetro returned no error", name)
		}
	}
}

func TestRetro_CheckNamesEachBrokenField(t *testing.T) {
	t.Parallel()
	doc := "---\nschema: incident-retro/2\nid: BAD\ntitle: \"\"\nstatus: scoped\ntrigger: {kind: brake}\nscope: {events: 3, mapped: 1}\nwindow: {from: \"2026-11-29T20:00:00Z\", to: \"2026-11-29T08:00:00Z\"}\n---\n"
	probs := incidentkb.CheckRetroBytes("2026-11-29-x", []byte(doc))
	for _, want := range []string{"schema", "invalid id", "missing title", "scope events", "window"} {
		if !anyContains(probs, want) {
			t.Errorf("problems %v do not name %q", probs, want)
		}
	}
}

func TestRetro_ListSkipsARetrospective(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, incidentkb.RelDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2026-11-29-wave-194-retrospective.md"), []byte(retroFixtureDoc), 0o600); err != nil {
		t.Fatal(err)
	}
	rows, err := incidentkb.List(root, "", "")
	if err != nil || len(rows) != 0 {
		t.Errorf("List = %+v, %v, want no rows and no error", rows, err)
	}
	if probs, _, err := incidentkb.CheckWith(root, "2026-11-29-wave-194-retrospective", incidentkb.Resolver{}); err != nil || len(probs) != 0 {
		t.Errorf("CheckWith = %v, %v, want a clean retrospective", probs, err)
	}
	if probs, _, err := incidentkb.Check(root, "2026-11-29-wave-194-retrospective"); err != nil || len(probs) != 0 {
		t.Errorf("Check = %v, %v, want a clean retrospective", probs, err)
	}
}

func TestRetro_SignalRecordsMapsEachSignalCodeToTheFirstRecordThatNamesIt(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, incidentkb.RelDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	record := func(id, signals string) string {
		return "---\nschema: incident-record/1\nid: " + id + "\ntitle: t\nlevel: record\nstatus: open\nselfheal: none\nfingerprint: f\nsignals: [" + signals + "]\nprs: []\ncommits: []\nitems: []\nactions: []\n---\n"
	}
	files := map[string]string{
		"2026-12-01-a.md":                      record("2026-12-01-a", "CODE_ONE, CODE_TWO"),
		"2026-12-02-b.md":                      record("2026-12-02-b", "CODE_TWO"),
		"2026-11-29-wave-194-retrospective.md": retroFixtureDoc,
		"2026-11-01-legacy.md":                 "# legacy\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := incidentkb.SignalRecords(root)
	if err != nil || len(got) != 2 || got["CODE_ONE"] != "2026-12-01-a" || got["CODE_TWO"] != "2026-12-01-a" {
		t.Errorf("SignalRecords = %v, %v, want both codes on the first record", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2026-12-03-bad.md"), []byte("---\nbroken\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := incidentkb.SignalRecords(root); err == nil {
		t.Error("SignalRecords accepted a record that does not parse")
	}
}
