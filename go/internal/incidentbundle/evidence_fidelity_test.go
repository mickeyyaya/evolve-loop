package incidentbundle_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/evidencex"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
)

const (
	fidArchiveCapBytes = 1 << 30
	fidPlentyBytes     = 1 << 30
	fidArchiveCapKey   = "incident.evidence.archive_cap_bytes"
	fidSmallBytes      = 168
)

func fidLimits(budget, sourceCap int) incidentbundle.Limits {
	return incidentbundle.Limits{BudgetBytes: budget, SourceCapBytes: sourceCap, ArchiveCapBytes: fidArchiveCapBytes}
}

func fidBuildLog(tag string, lines int) string {
	var b strings.Builder
	for i := 0; i < lines; i++ {
		fmt.Fprintf(&b, "build step %03d of %s finished ok\n", i, tag)
	}
	return b.String()
}

func fidRowLog(lines, width int) string {
	var b strings.Builder
	for i := 0; i < lines; i++ {
		fmt.Fprintf(&b, "row %03d %s\n", i, strings.Repeat("a", width-9))
	}
	return b.String()
}

func fidUniqueErrors(tag string, lines int) string {
	var b strings.Builder
	for i := 0; i < lines; i++ {
		fmt.Fprintf(&b, "ERROR %s component %c%c failed hard\n", tag, 'a'+rune(i/26), 'a'+rune(i%26))
	}
	return b.String()
}

func fidSmallSource() string { return strings.Repeat("a", fidSmallBytes-1) + "\n" }

func fidHexLog(seed uint64) string {
	rng := rand.New(rand.NewPCG(seed, 2744))
	var b strings.Builder
	for line := 0; line < 36; line++ {
		words := make([]string, 8)
		for i := range words {
			words[i] = fmt.Sprintf("%04x", rng.UintN(1<<16))
		}
		b.WriteString(strings.Join(words, " ") + "\n")
	}
	return b.String()
}

func fidAdd(t *testing.T, root, name, body string, lim incidentbundle.Limits) incidentbundle.Result {
	t.Helper()
	res, err := incidentbundle.Add(root, bundleID, writeSource(t, name, body), lim, fixedNow)
	if err != nil {
		t.Fatalf("Add %s: %v", name, err)
	}
	return res
}

func fidArchive(t *testing.T, root string) evidencex.EvidenceArchive {
	t.Helper()
	archive, err := evidencex.NewLocalArchive(incidentbundle.ArchiveDir(root), fidArchiveCapBytes)
	if err != nil {
		t.Fatal(err)
	}
	return archive
}

func fidAssertArchived(t *testing.T, archive evidencex.EvidenceArchive, entry incidentbundle.Entry, raw string) {
	t.Helper()
	got, err := archive.Get(entry.SourceSHA256)
	if err != nil {
		t.Errorf("%s (%s): Get(source_sha256) failed: %v", entry.ID, entry.State, err)
		return
	}
	if string(got) != raw || sumHex(got) != entry.SourceSHA256 {
		t.Errorf("%s (%s): the archive returned %d bytes, want the %d raw bytes with source_sha256 %s", entry.ID, entry.State, len(got), len(raw), entry.SourceSHA256)
	}
}

func fidKeptBytes(m incidentbundle.Manifest) int {
	total := 0
	for _, e := range m.Entries {
		if e.State != incidentbundle.StatePointer {
			total += int(e.Bytes)
		}
	}
	return total
}

func fidDiskBytes(t *testing.T, root string) int {
	t.Helper()
	files, err := os.ReadDir(bundleDir(root))
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, f := range files {
		if f.Name() == incidentbundle.ManifestName {
			continue
		}
		info, err := f.Info()
		if err != nil {
			t.Fatal(err)
		}
		total += int(info.Size())
	}
	return total
}

func fidSnapshot(t *testing.T, root string) string {
	t.Helper()
	files, err := os.ReadDir(bundleDir(root))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, f := range files {
		body, err := os.ReadFile(filepath.Join(bundleDir(root), f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "%s %d %s\n", f.Name(), len(body), sumHex(body))
	}
	return b.String()
}

func fidThreeSources() []struct{ name, body string } {
	return []struct{ name, body string }{
		{"alpha.log", fidBuildLog("alpha", 200)},
		{"beta.log", fidBuildLog("beta", 170)},
		{"gamma.log", fidBuildLog("gamma", 140)},
	}
}

func fidAddThree(t *testing.T, root string, lim incidentbundle.Limits) incidentbundle.Result {
	t.Helper()
	var last incidentbundle.Result
	for _, s := range fidThreeSources() {
		last = fidAdd(t, root, s.name, s.body, lim)
	}
	return last
}

func fidAssertCheckClean(t *testing.T, root string) {
	t.Helper()
	problems, err := incidentbundle.Check(root, bundleID)
	if err != nil || len(problems) != 0 {
		t.Errorf("Check: problems %v, err %v; want a clean bundle", problems, err)
	}
}

func TestAdd_ArchivesTheRawSourceBeforeADemotion(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	last := fidAddThree(t, root, fidLimits(12000, 10000))
	manifest := readManifest(t, root)
	archive := fidArchive(t, root)
	sources := fidThreeSources()
	if len(manifest.Entries) != len(sources) {
		t.Fatalf("manifest holds %d entries, want %d", len(manifest.Entries), len(sources))
	}
	demoted := 0
	for i, entry := range manifest.Entries {
		fidAssertArchived(t, archive, entry, sources[i].body)
		if entry.State != incidentbundle.StateFull {
			demoted++
		}
	}
	if demoted == 0 {
		t.Fatal("the scenario must demote at least one entry, or the test proves nothing")
	}
	if len(last.Demotions) != 1 || last.Demotions[0].ID != "src-02" || last.Demotions[0].From != incidentbundle.StateFull {
		t.Errorf("the third add reported demotions %+v, want one demotion of src-02 from full", last.Demotions)
	}
	fidAssertCheckClean(t, root)
}

func TestAdd_DemotesTheLargestFullEntryFirst(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	fidAddThree(t, root, fidLimits(12000, 10000))
	manifest := readManifest(t, root)
	want := []string{incidentbundle.StateExtract, incidentbundle.StateExtract, incidentbundle.StateFull}
	for i, entry := range manifest.Entries {
		if entry.State != want[i] {
			t.Errorf("%s is %s, want %s: the largest full entry goes first", entry.ID, entry.State, want[i])
		}
	}
	for _, entry := range manifest.Entries[:2] {
		if entry.Bytes <= 0 || entry.Path == "" || entry.SHA256 == "" {
			t.Errorf("%s: an extract keeps its copy, got %+v", entry.ID, entry)
		}
	}
}

func TestAdd_DemotesTheLargestExtractToAnArchivedPointer(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	sources := fidThreeSources()
	for _, s := range sources {
		fidAdd(t, root, s.name, s.body, fidLimits(fidPlentyBytes, fidPlentyBytes))
	}
	small := fidBuildLog("delta", 20)
	fidAdd(t, root, "delta.log", small, fidLimits(4000, 10000))
	manifest := readManifest(t, root)
	raws := append(func() []string {
		var out []string
		for _, s := range sources {
			out = append(out, s.body)
		}
		return out
	}(), small)
	archive := fidArchive(t, root)
	pointers := 0
	for i, entry := range manifest.Entries {
		fidAssertArchived(t, archive, entry, raws[i])
		if entry.State != incidentbundle.StatePointer {
			continue
		}
		pointers++
		if entry.Path != "" || entry.SHA256 != "" {
			t.Errorf("%s: a pointer keeps no copy, got path %q sha256 %q", entry.ID, entry.Path, entry.SHA256)
		}
	}
	if pointers == 0 {
		t.Fatal("the budget forces at least one pointer")
	}
	if got := fidKeptBytes(manifest); got > 4000 {
		t.Errorf("the kept copies hold %d bytes, over the budget of 4000", got)
	}
	fidAssertCheckClean(t, root)
}

func TestAdd_TheBundleNeverExceedsTheBudget(t *testing.T) {
	t.Parallel()
	const budget, sourceCap = 2000, 1500
	orders := map[string][]string{"small-then-big": {"small", "big"}, "big-then-small": {"big", "small"}}
	for name, order := range orders {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			lim := fidLimits(budget, sourceCap)
			bodies := map[string]string{"small": fidSmallSource(), "big": fidUniqueErrors("first", 400)}
			for _, key := range order {
				fidAdd(t, root, key+".log", bodies[key], lim)
			}
			manifest := readManifest(t, root)
			for _, entry := range manifest.Entries {
				if strings.HasSuffix(entry.SourceAddress, "small.log") {
					if entry.State != incidentbundle.StateFull || entry.Bytes != fidSmallBytes {
						t.Errorf("%s: the %d-byte file must stay full, got state %s with %d bytes", entry.ID, fidSmallBytes, entry.State, entry.Bytes)
					}
				}
				if strings.HasSuffix(entry.SourceAddress, "big.log") && (entry.State != incidentbundle.StateExtract || entry.Bytes > sourceCap) {
					t.Errorf("%s: the large log must enter as an extract of at most %d bytes, got %s with %d", entry.ID, sourceCap, entry.State, entry.Bytes)
				}
			}
			for round := 0; round < 4; round++ {
				fidAdd(t, root, fmt.Sprintf("more-%d.log", round), fidUniqueErrors(fmt.Sprintf("round%d", round), 400), lim)
				current := readManifest(t, root)
				if kept, disk := fidKeptBytes(current), fidDiskBytes(t, root); kept > budget || disk > budget {
					t.Fatalf("round %d: manifest holds %d bytes and disk holds %d, budget %d", round, kept, disk, budget)
				}
				fidAssertCheckClean(t, root)
			}
		})
	}
}

func TestAdd_AFailedArchiveWriteChangesNothing(t *testing.T) {
	t.Parallel()
	blockArchive := func(t *testing.T, root string) {
		t.Helper()
		archiveDir := incidentbundle.ArchiveDir(root)
		if err := os.RemoveAll(archiveDir); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(archiveDir), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(archiveDir, []byte("not a folder"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("a-new-bundle-is-not-created", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		blockArchive(t, root)
		_, err := incidentbundle.Add(root, bundleID, writeSource(t, "a.log", "ERROR boom\n"), fidLimits(12000, 10000), fixedNow)
		if err == nil {
			t.Fatal("want an error when the archive cannot be written")
		}
		if _, statErr := os.Stat(bundleDir(root)); !os.IsNotExist(statErr) {
			t.Errorf("the failed add left a bundle folder behind: %v", statErr)
		}
	})
	t.Run("a-bundle-due-for-a-demotion-keeps-every-entry", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		fidAddThree(t, root, fidLimits(fidPlentyBytes, fidPlentyBytes))
		blockArchive(t, root)
		before := fidSnapshot(t, root)
		_, err := incidentbundle.Add(root, bundleID, writeSource(t, "delta.log", fidBuildLog("delta", 190)), fidLimits(9000, 10000), fixedNow)
		if err == nil {
			t.Fatal("want an error when the archive cannot be written")
		}
		if after := fidSnapshot(t, root); after != before {
			t.Errorf("the failed add changed the bundle\nbefore:\n%s\nafter:\n%s", before, after)
		}
		for _, entry := range readManifest(t, root).Entries {
			if entry.State != incidentbundle.StateFull {
				t.Errorf("%s changed state to %s although the archive write failed", entry.ID, entry.State)
			}
		}
	})
}

func TestAdd_AWriteOverTheArchiveCapFailsTheAddAndNamesThePolicyKey(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	lim := incidentbundle.Limits{BudgetBytes: fidPlentyBytes, SourceCapBytes: fidPlentyBytes, ArchiveCapBytes: 3000}
	succeeded := 0
	for seed := uint64(1); seed <= 8; seed++ {
		before := ""
		if succeeded > 0 {
			before = fidSnapshot(t, root)
		}
		_, err := incidentbundle.Add(root, bundleID, writeSource(t, fmt.Sprintf("hex-%d.log", seed), fidHexLog(seed)), lim, fixedNow)
		if err == nil {
			succeeded++
			continue
		}
		var capErr *incidentbundle.ArchiveCapError
		if !errors.As(err, &capErr) || capErr.PolicyKey != fidArchiveCapKey {
			t.Errorf("the error %v must be an *ArchiveCapError that names the policy key %s", err, fidArchiveCapKey)
		}
		if succeeded == 0 {
			t.Fatal("the first source fits the cap and must be archived")
		}
		if after := fidSnapshot(t, root); after != before {
			t.Errorf("the refused add changed the bundle\nbefore:\n%s\nafter:\n%s", before, after)
		}
		return
	}
	t.Fatal("eight sources of 1,400 bytes never crossed an archive cap of 3,000 bytes")
}

func TestAdd_ASourceAboveTheCapEntersAsAnExtract(t *testing.T) {
	t.Parallel()
	const sourceCap = 3000
	root := t.TempDir()
	lim := fidLimits(fidPlentyBytes, sourceCap)
	exact := fidAdd(t, root, "exact.log", fidRowLog(100, 30), lim)
	over := fidAdd(t, root, "over.log", fidRowLog(101, 30), lim)
	if exact.Entry.State != incidentbundle.StateFull || len(exact.Demotions) != 0 {
		t.Errorf("a source of exactly the cap stays full, got %+v", exact)
	}
	if over.Entry.State != incidentbundle.StateExtract || over.Entry.Bytes > sourceCap || over.Entry.Bytes >= 101*30 || len(over.Demotions) != 0 {
		t.Errorf("a source above the cap enters as an extract that fits the cap and is not a demotion, got %+v", over)
	}
	archive := fidArchive(t, root)
	fidAssertArchived(t, archive, exact.Entry, fidRowLog(100, 30))
	fidAssertArchived(t, archive, over.Entry, fidRowLog(101, 30))
	fidAssertCheckClean(t, root)
}

func TestAdd_AnExtractCopyLosesTheAccountNameAndPassesCheck(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var b strings.Builder
	for i := 0; i < 300; i++ {
		if i == 100 {
			b.WriteString("ERROR TestRunGCCheck_CLIModesAndErrors could not open /Users/jdoe/build/out.log\n")
			continue
		}
		fmt.Fprintf(&b, "filler row %03d\n", i)
	}
	res := fidAdd(t, root, "account.log", b.String(), fidLimits(fidPlentyBytes, 1000))
	if res.Entry.State != incidentbundle.StateExtract {
		t.Fatalf("the source is above the cap and must enter as an extract, got %s", res.Entry.State)
	}
	copied, err := os.ReadFile(filepath.Join(bundleDir(root), res.Entry.Path))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(copied), "jdoe") || !strings.Contains(string(copied), "/Users/[ACCOUNT]/") || !strings.Contains(string(copied), "TestRunGCCheck_CLIModesAndErrors") {
		t.Errorf("the extract %q must hold [ACCOUNT] for the account and keep the test name", copied)
	}
	fidAssertCheckClean(t, root)
}

func TestAdd_ReturnsTheHeldEntryForARepeatSourceWithoutADemotion(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	lim := fidLimits(12000, 10000)
	body := fidBuildLog("repeat", 50)
	first := fidAdd(t, root, "one.log", body, lim)
	second := fidAdd(t, root, "two.log", body, lim)
	if second.Entry.ID != first.Entry.ID || len(second.Demotions) != 0 || len(readManifest(t, root).Entries) != 1 {
		t.Errorf("a repeat source returns the held entry and changes nothing, got first %+v second %+v", first.Entry, second)
	}
}

func TestCheck_FlagsAPointerWhoseSourceIsNotArchived(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, s := range fidThreeSources() {
		fidAdd(t, root, s.name, s.body, fidLimits(fidPlentyBytes, fidPlentyBytes))
	}
	fidAdd(t, root, "delta.log", fidBuildLog("delta", 20), fidLimits(4000, 10000))
	fidAssertCheckClean(t, root)
	var pointers []string
	for _, entry := range readManifest(t, root).Entries {
		if entry.State == incidentbundle.StatePointer {
			pointers = append(pointers, entry.ID)
		}
	}
	if len(pointers) == 0 {
		t.Fatal("the scenario must hold a pointer")
	}
	if err := os.RemoveAll(incidentbundle.ArchiveDir(root)); err != nil {
		t.Fatal(err)
	}
	problems, err := incidentbundle.Check(root, bundleID)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range pointers {
		named := false
		for _, p := range problems {
			named = named || (strings.Contains(p, id) && strings.Contains(p, "archive"))
		}
		if !named {
			t.Errorf("Check must name pointer %s as having no archived source, got %v", id, problems)
		}
	}
	if _, statErr := os.Stat(incidentbundle.ArchiveDir(root)); !os.IsNotExist(statErr) {
		t.Errorf("Check is read-only and must not create the archive folder: %v", statErr)
	}
}
