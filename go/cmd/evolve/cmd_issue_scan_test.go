package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
)

const (
	scanTestID    = "2026-11-30-scan-fixture"
	scanTestToken = "Zq8Xv3Lp0Rt7Ym2Kc9Wd4Hs6Jb1Nf5Ga8Ue3OiPx"
)

func scanTestSource(t *testing.T) (path, raw string) {
	t.Helper()
	raw = "TestRunGCCheck_CLIModesAndErrors passed\nsession " + scanTestToken + "\nopen /Users/jdoe/ai/x.log\n"
	path = filepath.Join(t.TempDir(), "Users", "jdoe", "run.log")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, raw
}

func TestRunIssue_AddRedactsWhatCheckFlags(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	src, raw := scanTestSource(t)
	if out, code := runIssueArgs("evidence", "add", "--project-root", root, scanTestID, src); code != 0 {
		t.Fatalf("evidence add: exit %d\n%s", code, out)
	}
	if out, code := runIssueArgs("check", "--project-root", root, scanTestID); code != 0 || !strings.Contains(out, "ok "+scanTestID) {
		t.Fatalf("check after add: exit %d\n%s", code, out)
	}
	dir := filepath.Join(root, "knowledge-base", "incidents", scanTestID)
	copied, err := os.ReadFile(filepath.Join(dir, "src-01-run.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(copied), scanTestToken) || strings.Contains(string(copied), "jdoe") || !strings.Contains(string(copied), "TestRunGCCheck_CLIModesAndErrors passed") {
		t.Errorf("copy %q must drop the token and the account and keep the test name", copied)
	}
	manifest := readScanManifest(t, dir)
	entry := manifest.Entries[0]
	rawSum := sha256.Sum256([]byte(raw))
	if strings.Contains(entry.SourceAddress, "jdoe") || !strings.Contains(entry.SourceAddress, "/Users/[ACCOUNT]/") || entry.SourceSHA256 != hex.EncodeToString(rawSum[:]) {
		t.Errorf("manifest entry %+v: want [ACCOUNT] in source_address and the raw digest in source_sha256", entry)
	}
}

func TestRunIssue_CheckFlagsATokenPlantedInACopy(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	clean := filepath.Join(t.TempDir(), "clean.log")
	if err := os.WriteFile(clean, []byte("clean line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := runIssueArgs("evidence", "add", "--project-root", root, scanTestID, clean); code != 0 {
		t.Fatalf("evidence add: exit %d\n%s", code, out)
	}
	dir := filepath.Join(root, "knowledge-base", "incidents", scanTestID)
	planted := []byte("session " + scanTestToken + "\n")
	if err := os.WriteFile(filepath.Join(dir, "src-01-clean.log"), planted, 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := readScanManifest(t, dir)
	sum := sha256.Sum256(planted)
	manifest.Entries[0].SHA256 = hex.EncodeToString(sum[:])
	updated, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), updated, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, code := runIssueArgs("check", "--project-root", root, scanTestID); code != 1 || !strings.Contains(out, "FAIL "+scanTestID) {
		t.Errorf("check on a planted token: exit %d, want 1 with a FAIL line\n%s", code, out)
	}
}

func readScanManifest(t *testing.T, dir string) incidentbundle.Manifest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest incidentbundle.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	return manifest
}
