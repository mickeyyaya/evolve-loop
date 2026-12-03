package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/evidencex"
)

const demoteTestID = "2026-12-03-demote-fixture"

var demoteLineRE = regexp.MustCompile(`^demote ` + demoteTestID + ` (src-\d+) from=full to=(extract|pointer)$`)

func demoteBuildLog(tag string, lines int) string {
	rows := make([]string, lines)
	for i := range rows {
		rows[i] = fmt.Sprintf("build step %03d of %s finished ok\n", i, tag)
	}
	return strings.Join(rows, "")
}

func demoteHexLog(lines int) string {
	rng := rand.New(rand.NewPCG(2744, 14))
	var b strings.Builder
	for i := 0; i < lines; i++ {
		words := make([]string, 8)
		for j := range words {
			words[j] = fmt.Sprintf("%04x", rng.UintN(1<<16))
		}
		b.WriteString(strings.Join(words, " ") + "\n")
	}
	return b.String()
}

func demoteRoot(t *testing.T, evidencePolicy string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o750); err != nil {
		t.Fatal(err)
	}
	body := `{"incident":{"evidence":{` + evidencePolicy + `}}}`
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func demoteAdd(t *testing.T, root, name, body string) (stdout, stderr string, code int) {
	t.Helper()
	src := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code = runIssue([]string{"evidence", "add", "--project-root", root, demoteTestID, src}, nil, &out, &errOut)
	return out.String(), errOut.String(), code
}

func demoteLines(stdout string) (evidence string, demotions []string) {
	for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		switch {
		case strings.HasPrefix(line, "evidence "):
			evidence = line
		case strings.HasPrefix(line, "demote "):
			demotions = append(demotions, line)
		}
	}
	return evidence, demotions
}

func TestIssueEvidenceAdd_PrintsOneLineForEachDemotion(t *testing.T) {
	t.Parallel()
	root := demoteRoot(t, `"budget_bytes":12000,"source_cap_bytes":10000`)
	cases := []struct {
		name, body, demotedID string
	}{
		{"alpha.log", demoteBuildLog("alpha", 200), ""},
		{"beta.log", demoteBuildLog("beta", 170), "src-01"},
		{"gamma.log", demoteBuildLog("gamma", 140), "src-02"},
	}
	for i, tc := range cases {
		stdout, stderr, code := demoteAdd(t, root, tc.name, tc.body)
		if code != 0 {
			t.Fatalf("add %d: exit %d\n%s%s", i+1, code, stdout, stderr)
		}
		_, demotions := demoteLines(stdout)
		if tc.demotedID == "" {
			if len(demotions) != 0 {
				t.Errorf("add %d demoted nothing, got lines %q", i+1, demotions)
			}
			continue
		}
		if len(demotions) != 1 {
			t.Fatalf("add %d: want one demotion line, got %q\nstdout:\n%s", i+1, demotions, stdout)
		}
		match := demoteLineRE.FindStringSubmatch(demotions[0])
		if match == nil || match[1] != tc.demotedID {
			t.Errorf("add %d: line %q must read `demote <id> %s from=full to=<state>`", i+1, demotions[0], tc.demotedID)
		}
	}
}

func TestIssueEvidenceAdd_FirstLineGivesTheStateOfTheNewEntry(t *testing.T) {
	t.Parallel()
	root := demoteRoot(t, `"budget_bytes":12000,"source_cap_bytes":3000`)
	cases := []struct {
		name, body, wantPrefix string
	}{
		{"small.log", demoteBuildLog("small", 10), "evidence " + demoteTestID + " src-01 state=full"},
		{"large.log", demoteBuildLog("large", 200), "evidence " + demoteTestID + " src-02 state=extract"},
	}
	for _, tc := range cases {
		stdout, stderr, code := demoteAdd(t, root, tc.name, tc.body)
		if code != 0 {
			t.Fatalf("add %s: exit %d\n%s%s", tc.name, code, stdout, stderr)
		}
		line, demotions := demoteLines(stdout)
		if !strings.HasPrefix(line, tc.wantPrefix) || len(demotions) != 0 {
			t.Errorf("add %s: first line %q with demotions %q, want prefix %q and no demotion", tc.name, line, demotions, tc.wantPrefix)
		}
	}
}

func TestIssueEvidenceAdd_AWriteOverTheArchiveCapExitsOneAndNamesThePolicyKey(t *testing.T) {
	t.Parallel()
	root := demoteRoot(t, `"archive_cap_bytes":3000`)
	stdout, stderr, code := demoteAdd(t, root, "huge.log", demoteHexLog(400))
	if code != 1 || !strings.Contains(stderr, "incident.evidence.archive_cap_bytes") || strings.Contains(stdout, "evidence "+demoteTestID) {
		t.Errorf("exit %d stdout %q stderr %q: want exit 1, the policy key on stderr and no evidence line", code, stdout, stderr)
	}
}

func demoteArchiveDirHolding(t *testing.T, root, sourceSHA string) string {
	t.Helper()
	var found string
	walkErr := filepath.WalkDir(filepath.Join(root, ".evolve"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasPrefix(d.Name(), sourceSHA) {
			found = filepath.Dir(path)
		}
		return err
	})
	if walkErr != nil {
		t.Fatal(walkErr)
	}
	return found
}

func TestIssueEvidenceAdd_ArchivesTheRawSourceThroughTheProductionCaller(t *testing.T) {
	t.Parallel()
	root := demoteRoot(t, `"budget_bytes":12000,"source_cap_bytes":3000`)
	raw := demoteBuildLog("wired", 200)
	if stdout, stderr, code := demoteAdd(t, root, "wired.log", raw); code != 0 {
		t.Fatalf("add: exit %d\n%s%s", code, stdout, stderr)
	}
	sum := sha256.Sum256([]byte(raw))
	dir := demoteArchiveDirHolding(t, root, hex.EncodeToString(sum[:]))
	if dir == "" {
		t.Fatal("the CLI wrote no archive object for the raw source under .evolve")
	}
	archive, err := evidencex.NewLocalArchive(dir, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	got, err := archive.Get(hex.EncodeToString(sum[:]))
	if err != nil || string(got) != raw {
		t.Errorf("archive.Get returned %d bytes, err %v; want the %d raw bytes", len(got), err, len(raw))
	}
}
