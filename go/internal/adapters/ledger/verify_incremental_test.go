package ledger

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
)

func twoSegmentLedger(t *testing.T) (*FileLedger, string) {
	t.Helper()
	l, dir, _ := sealTwice(t)
	if err := l.Seal(context.Background(), 3); err != nil {
		t.Fatal(err)
	}
	if err := l.Verify(context.Background()); err != nil {
		t.Fatalf("fixture must verify before tampering: %v", err)
	}
	return l, dir
}

func flipByte(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)/2] ^= 0xff
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func segmentPathOf(dir string, n string) string {
	return filepath.Join(dir, segmentsDirName, "seg-"+n+".jsonl.gz")
}

func writeManifestLines(t *testing.T, dir string, lines [][]byte) {
	t.Helper()
	if err := os.WriteFile(manifestPathOf(dir), append(bytes.Join(lines, []byte("\n")), '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestVerify_AFlippedByteInAnyEverSealedSegmentFailsWithChainBroken(t *testing.T) {
	t.Parallel()
	for _, seg := range []string{"0001", "0002"} {
		l, dir := twoSegmentLedger(t)
		flipByte(t, segmentPathOf(dir, seg))

		err := l.Verify(context.Background())

		if !errors.Is(err, core.ErrLedgerChainBroken) {
			t.Errorf("flip in seg-%s: Verify err = %v, want ErrLedgerChainBroken", seg, err)
		}
	}
}

func TestVerify_ATamperedManifestFailsWithChainBrokenAndManifestMismatch(t *testing.T) {
	t.Parallel()
	cases := map[string]func(t *testing.T, dir string, lines [][]byte){
		"first line dropped": func(t *testing.T, dir string, lines [][]byte) { writeManifestLines(t, dir, lines[1:]) },
		"last line dropped":  func(t *testing.T, dir string, lines [][]byte) { writeManifestLines(t, dir, lines[:1]) },
		"line corrupted": func(t *testing.T, dir string, lines [][]byte) {
			writeManifestLines(t, dir, [][]byte{lines[0], []byte("{")})
		},
		"summary edited": func(t *testing.T, dir string, lines [][]byte) {
			writeManifestLines(t, dir, [][]byte{bytes.Replace(lines[0], []byte(`"lines":8`), []byte(`"lines":9`), 1), lines[1]})
		},
		"file deleted": func(t *testing.T, dir string, _ [][]byte) { _ = os.Remove(manifestPathOf(dir)) },
		"summary not an object": func(t *testing.T, dir string, lines [][]byte) {
			writeManifestLines(t, dir, [][]byte{lines[0], []byte(`{"segment":"` + segRel("0002") + `","summary":7}`)})
		},
	}
	for name, tamper := range cases {
		l, dir := twoSegmentLedger(t)
		tamper(t, dir, manifestFileLines(t, dir))

		err := l.Verify(context.Background())

		if !errors.Is(err, core.ErrLedgerChainBroken) || !errors.Is(err, errManifestMismatch) {
			t.Errorf("%s: Verify err = %v, want ErrLedgerChainBroken and errManifestMismatch", name, err)
		}
	}
}

func segRel(n string) string { return segmentsDirName + "/seg-" + n + ".jsonl.gz" }

func TestVerify_ABoundManifestWithASummaryThatNamesAWrongGzShaFails(t *testing.T) {
	t.Parallel()
	forgeries := map[string]func(line []byte) []byte{
		"wrong gz sha": func(line []byte) []byte {
			return bytes.Replace(line, []byte(`"gz_sha256":"`), []byte(`"gz_sha256":"00`), 1)
		},
		"summary scalar": func([]byte) []byte { return []byte(`{"segment":"` + segRel("0002") + `","summary":7}`) },
	}
	for name, forge := range forgeries {
		l, dir := twoSegmentLedger(t)
		lines := manifestFileLines(t, dir)
		forged := forge(lines[1])
		writeManifestLines(t, dir, [][]byte{lines[0], forged})
		live := ledgerLines(t, dir)
		last, _ := decodeSealRecord(live[len(live)-1])
		last.ManifestSHA256 = sha256Hex(manifestBytes([]manifestLine{{raw: lines[0]}, {raw: forged}}))
		appendCraftedSeal(t, l, last)

		if err := l.Verify(context.Background()); !errors.Is(err, core.ErrLedgerChainBroken) {
			t.Errorf("%s: Verify err = %v, want ErrLedgerChainBroken", name, err)
		}
	}
}

func TestVerify_ManifestLinesPastTheNewestSealAreIgnoredAndSealsWithoutAHashAreSkipped(t *testing.T) {
	t.Parallel()
	l, dir := twoSegmentLedger(t)
	extra := append(manifestFileLines(t, dir), []byte(`{"segment":"`+segRel("0003")+`","summary":{}}`))
	writeManifestLines(t, dir, extra)
	if err := l.Verify(context.Background()); err != nil {
		t.Fatalf("a manifest line written before its seal (crash) must not fail Verify: %v", err)
	}

	legacy, ldir := seedLedger(t, 12)
	anchor, err := legacy.sealLocked(4)
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.appendChainedLocked(chainInto(anchor)); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Verify(context.Background()); err != nil {
		t.Fatalf("a pre-C11 seal carries no manifest hash and must verify: %v", err)
	}
	if _, err := os.Stat(manifestPathOf(ldir)); !os.IsNotExist(err) {
		t.Fatalf("fixture drift: pre-C11 ledger has a manifest: %v", err)
	}
}

func TestVerify_ASegmentItCannotReadIsAnError(t *testing.T) {
	l, _ := twoSegmentLedger(t)
	var err error
	withHooks(ledgerHooks{readF: failingReadF(func(p string) bool { return strings.HasSuffix(p, ".jsonl.gz") })}, func() {
		err = l.Verify(context.Background())
	})
	if !errors.Is(err, errForced) {
		t.Fatalf("Verify err = %v, want the read failure", err)
	}
}

func TestVerifyDeep_AnInteriorEditOfASealedLineStillFails(t *testing.T) {
	t.Parallel()
	l, dir := twoSegmentLedger(t)
	lines, _, err := readSegment(segmentPathOf(dir, "0001"))
	if err != nil {
		t.Fatal(err)
	}
	lines[2] = bytes.Replace(lines[2], []byte("entry-2"), []byte("entry-X"), 1)
	if err := writeSegment(segmentPathOf(dir, "0001"), append(bytes.Join(lines, []byte("\n")), '\n')); err != nil {
		t.Fatal(err)
	}

	if err := l.VerifyDeep(context.Background()); !errors.Is(err, core.ErrLedgerChainBroken) {
		t.Fatalf("VerifyDeep err = %v, want ErrLedgerChainBroken", err)
	}
}

func TestVerifyDeep_RecomputesTheManifestFromTheSegmentsAndComparesItWithTheFile(t *testing.T) {
	t.Parallel()
	cases := map[string]func(lines [][]byte) [][]byte{
		"summary edited": func(l [][]byte) [][]byte {
			return [][]byte{bytes.Replace(l[0], []byte(`"lines":8`), []byte(`"lines":9`), 1), l[1]}
		},
		"line added": func(l [][]byte) [][]byte { return append(l, []byte(`{"segment":"x","summary":{}}`)) },
	}
	for name, edit := range cases {
		l, dir := twoSegmentLedger(t)
		writeManifestLines(t, dir, edit(manifestFileLines(t, dir)))

		err := l.VerifyDeep(context.Background())

		if !errors.Is(err, core.ErrLedgerChainBroken) || !errors.Is(err, errManifestMismatch) {
			t.Errorf("%s: VerifyDeep err = %v, want ErrLedgerChainBroken and errManifestMismatch", name, err)
		}
	}
}

func TestVerifyDeep_AnIntactManifestAndALedgerWithoutOneBothPass(t *testing.T) {
	t.Parallel()
	l, _ := twoSegmentLedger(t)
	if err := l.VerifyDeep(context.Background()); err != nil {
		t.Fatalf("intact: %v", err)
	}
	legacy, _ := seedLedger(t, 12)
	anchor, err := legacy.sealLocked(4)
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.appendChainedLocked(chainInto(anchor)); err != nil {
		t.Fatal(err)
	}
	if err := legacy.VerifyDeep(context.Background()); err != nil {
		t.Fatalf("no manifest: %v", err)
	}
}

func TestVerifyDeep_ReportsASummaryThatCannotBeRecomputed(t *testing.T) {
	t.Parallel()
	l, _ := sealOnceCrafted(t, func(rec *sealRecord) { rec.Summary = []byte(`7`) })
	if err := l.VerifyDeep(context.Background()); !errors.Is(err, errManifestMismatch) {
		t.Fatalf("VerifyDeep err = %v, want errManifestMismatch", err)
	}
}

func TestVerify_CostPerShipIsFarBelowTheFullWalkOnAPlaneSizedLedger(t *testing.T) {
	if testing.Short() {
		t.Skip("plane-sized fixture")
	}
	ctx := context.Background()
	l, _ := seedLedger(t, 6000)
	for keep := 5000; keep >= 1000; keep -= 1000 {
		if err := l.Seal(ctx, keep); err != nil {
			t.Fatal(err)
		}
	}
	incremental, deep := allocatedBytes(t, l.Verify), allocatedBytes(t, l.VerifyDeep)
	if incremental*3 > deep {
		t.Errorf("incremental Verify allocates %d bytes, not far below the full walk %d", incremental, deep)
	}
}

func allocatedBytes(t *testing.T, verify func(context.Context) error) uint64 {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if err := verify(context.Background()); err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func TestVerify_ALaterSealWithoutAHashKeepsTheEarlierBoundCheck(t *testing.T) {
	t.Parallel()
	l, dir := twoSegmentLedger(t)
	anchor, err := l.sealLocked(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.appendChainedLocked(chainInto(anchor)); err != nil {
		t.Fatal(err)
	}
	if err := l.Verify(context.Background()); err != nil {
		t.Fatalf("pre-tamper: %v", err)
	}
	flipByte(t, segmentPathOf(dir, "0001"))

	err = l.Verify(context.Background())

	if !errors.Is(err, core.ErrLedgerChainBroken) {
		t.Fatalf("Verify err = %v, want ErrLedgerChainBroken", err)
	}
}
