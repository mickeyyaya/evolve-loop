package testverdict

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/testkey"
)

type legacyRecord struct {
	Package  string
	Outcome  Outcome
	Key      testkey.Key
	Log      testkey.Log
	Gate     string
	StoredAt time.Time
}

type legacyEnvelope struct {
	Record legacyRecord
	Sum    string
}

func plantLegacy(t *testing.T, root string, r Record) string {
	t.Helper()
	old := legacyRecord{Package: r.Package, Outcome: r.Outcome, Key: r.Key, Log: r.Log, Gate: r.Gate, StoredAt: epoch}
	payload, err := json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])
	data, err := json.Marshal(legacyEnvelope{Record: old, Sum: hexSum})
	if err != nil {
		t.Fatal(err)
	}
	path := entryPath(root, r.Key.File, r.Key.Full, r.Gate)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return hexSum
}

func TestRecord_ARecordWrittenBeforeTheCycleFieldsStillOpensAndNeverMeetsTheSameCycleRule(t *testing.T) {
	s, root := newStore(t)
	rec := greenRecord(t)
	legacySum := plantLegacy(t, root, rec)

	got, ok := s.Lookup(rec.Key.File, currentEnv())

	if !ok {
		t.Fatal("a record sealed before Cycle, TreeID and ElapsedMS must still open")
	}
	if got.Cycle != 0 || got.TreeID != "" || got.ElapsedMS != 0 {
		t.Fatalf("an old record carries no cycle, tree id or elapsed time; got %d %q %d", got.Cycle, got.TreeID, got.ElapsedMS)
	}
	if checksum(got) != legacySum {
		t.Fatalf("the new fields must be omitted when empty, so the old checksum holds; got %s want %s", checksum(got), legacySum)
	}
}

func TestRecord_TheCycleFieldsSurviveAPutAndALookup(t *testing.T) {
	s, _ := newStore(t)
	rec := greenRecord(t)
	rec.Cycle, rec.TreeID, rec.ElapsedMS = 2721, "tree-abc", 1200
	mustPut(t, s, rec)

	got, ok := s.Lookup(rec.Key.File, currentEnv())

	if !ok || got.Cycle != 2721 || got.TreeID != "tree-abc" || got.ElapsedMS != 1200 {
		t.Fatalf("the cycle fields must round trip; got ok=%v %+v", ok, got)
	}
}
