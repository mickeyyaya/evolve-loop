package main

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
)

const committedRatchet = "../../.test-latency.json"

func seedFixture(goos string) string {
	return filepath.Join("testdata", "mb0-rusage-"+goos+".ndjson")
}

func seededCopy(t *testing.T, goos string) *ratchetFile {
	t.Helper()
	body, err := os.ReadFile(committedRatchet)
	if err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(t.TempDir(), "ratchet.json")
	if err := os.WriteFile(copyPath, body, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runWith("", "tighten", "-ratchet", copyPath, "-rusage", seedFixture(goos), "-goos", goos); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	rf, err := loadRatchet(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	return rf
}

func TestTighten_SeedsACopyOfTheCommittedFileOnEveryListedHeavyPackage(t *testing.T) {
	t.Parallel()
	for _, goos := range []string{"linux", "darwin"} {
		rf := seededCopy(t, goos)
		usage, err := loadRusage(seedFixture(goos))
		if err != nil {
			t.Fatal(err)
		}
		var missing []string
		for pkg, cpu := range usage {
			rec, held := rf.Packages[pkg]
			if held && cpu >= referenceCPU && rec.CPU[goos] <= 0 {
				missing = append(missing, pkg)
			}
		}
		sort.Strings(missing)
		if len(missing) > 0 {
			t.Errorf("%s: %d packages with %.0f s of CPU or more have no cpu value: %v", goos, len(missing), referenceCPU, missing)
		}
	}
}

func TestJudgeCPU_ASeededCopyJudgesAtLeastThreeReferencesOnTheDarwinSet(t *testing.T) {
	t.Parallel()
	rf := seededCopy(t, "darwin")
	usage, err := loadRusage(seedFixture("darwin"))
	if err != nil {
		t.Fatal(err)
	}
	judged := 0
	for _, v := range rf.judgeCPU(usage, "darwin") {
		if v.Judged {
			judged++
		}
		if v.failed() {
			t.Errorf("%s fails against the run that seeded it", v.Pkg)
		}
	}
	if judged < minReferences {
		t.Errorf("the darwin set judges %d packages, want at least %d", judged, minReferences)
	}
}

func writeRusageFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rusage.ndjson")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTighten_GoosFlagSeedsTheNamedOSAndDefaultsToTheHost(t *testing.T) {
	t.Parallel()
	ratchet := writeRatchetFile(t, `{"packages":{"p":{"class":"small","p90":50}}}`)
	rusage := writeRusageFile(t, `{"package":"p","user_s":3,"system_s":1}`+"\n")
	if code, _, errOut := runWith("", "tighten", "-ratchet", ratchet, "-rusage", rusage, "-goos", "plan9"); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if code, _, errOut := runWith("", "tighten", "-ratchet", ratchet, "-rusage", rusage); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	rf, err := loadRatchet(ratchet)
	if err != nil {
		t.Fatal(err)
	}
	cpu := rf.Packages["p"].CPU
	if cpu["plan9"] != 4 || cpu[runtime.GOOS] != 4 {
		t.Errorf("cpu = %v, want 4 for plan9 and for %s", cpu, runtime.GOOS)
	}
}
