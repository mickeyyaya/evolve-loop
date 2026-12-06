package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentbundle"
	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

const proveTestID = "2026-11-29-wave-194-retrospective"

func setupProveRepo(t *testing.T, probeScript string) (root, fixSHA, docPath string) {
	t.Helper()
	repo := gittest.Fixture(t)
	docRel := "docs/incidents/" + proveTestID + ".md"
	doc := "---\n" +
		"schema: incident-retro/1\n" +
		"id: " + proveTestID + "\n" +
		"title: wave 194 stopped on a shared verify-lock fault\n" +
		"wave: 194\n" +
		"window: {from: \"2026-11-29T08:00:00Z\", to: \"2026-11-29T20:00:00Z\"}\n" +
		"trigger: {kind: brake, step: A4, ev: src-01}\n" +
		"status: scoped\n" +
		"records: []\n" +
		"scope: {events: 0, mapped: 0, excluded: 0, unmapped: 0}\n" +
		"causes:\n" +
		"  - id: C1\n" +
		"    class: host-state-test\n" +
		"    claim: \"the build floor reads the host cache\"\n" +
		"    status: hypothesis\n" +
		"    deciding_step: \"plan review\"\n" +
		"    executing_step: \"build floor\"\n" +
		"    ruled_out: [{alt: \"disk was full\", ev: src-02}]\n" +
		"---\n\n# wave 194 stopped on a shared verify-lock fault\n"
	repo.Write("probe.sh", probeScript)
	repo.Write(docRel, doc)
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "before fix")
	repo.Write("fix.txt", "fixed\n")
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "apply fix")
	fixSHA = repo.Git("rev-parse", "HEAD")
	repo.Write("later.txt", "later\n")
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "later commit")
	return repo.Dir, fixSHA, filepath.Join(repo.Dir, filepath.FromSlash(docRel))
}

func TestProve_RedFirstStoresThreeRunsWithTheirDigests(t *testing.T) {
	t.Parallel()
	root, fixSHA, docPath := setupProveRepo(t, "echo probe-output\ntest -f fix.txt\n")
	out, code := runIssueArgs("prove", "--project-root", root, proveTestID, "--cause", "C1", "--kind", "red-first", "--fix", fixSHA, "--cmd", "sh probe.sh")
	if code != 0 {
		t.Fatalf("prove exit %d\n%s", code, out)
	}
	sum := sha256.Sum256([]byte("probe-output\n"))
	wantDigest := hex.EncodeToString(sum[:])
	if !strings.Contains(out, "confirmed") || !strings.Contains(out, wantDigest) {
		t.Errorf("stdout missing confirmed or digest %s:\n%s", wantDigest, out)
	}
	raw, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "status: confirmed") || !strings.Contains(text, "kind: red-first") || strings.Count(text, wantDigest) != 3 {
		t.Errorf("updated record does not hold confirmed red-first proof with 3 digests:\n%s", text)
	}
	manifestRaw, err := os.ReadFile(filepath.Join(root, "knowledge-base", "incidents", proveTestID, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var m struct {
		Entries []json.RawMessage `json:"entries"`
	}
	if err := json.Unmarshal(manifestRaw, &m); err != nil || len(m.Entries) != 3 {
		t.Errorf("manifest entries = %d (%v), want 3", len(m.Entries), err)
	}
	if checkOut, checkCode := runIssueArgs("check", "--project-root", root, proveTestID); checkCode != 0 {
		t.Errorf("check after prove failed (exit %d):\n%s", checkCode, checkOut)
	}
}

func TestProve_AGreenRunBeforeTheFixKeepsTheHypothesis(t *testing.T) {
	t.Parallel()
	root, fixSHA, docPath := setupProveRepo(t, "echo probe-output\ntrue\n")
	marker := filepath.Join(t.TempDir(), "ran.marker")
	out, code := runIssueArgs("prove", "--project-root", root, proveTestID, "--cause", "C1", "--kind", "red-first", "--fix", fixSHA, "--cmd", "touch "+marker+" && sh probe.sh")
	if code != 1 {
		t.Errorf("prove with green pre-fix run exited %d, want 1\n%s", code, out)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Errorf("command did not run before fix: %v", err)
	}
	raw, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "status: hypothesis") || strings.Contains(text, "status: confirmed") {
		t.Errorf("record must keep hypothesis status:\n%s", text)
	}
}

func TestProve_ControlledRerunAndRefuted(t *testing.T) {
	t.Parallel()
	root, _, docPath := setupProveRepo(t, "echo env-run\ntest \"$PROVE_SWITCH\" = \"on\"\n")
	out, code := runIssueArgs("prove", "--project-root", root, "--cause", "C1", "--kind", "controlled-rerun", "--factor", "PROVE_SWITCH=on", "--cmd", "sh probe.sh", "--", proveTestID)
	if code != 0 || !strings.Contains(out, "confirmed") {
		t.Fatalf("controlled-rerun exit %d:\n%s", code, out)
	}
	raw, _ := os.ReadFile(docPath)
	if !strings.Contains(string(raw), "kind: controlled-rerun") || !strings.Contains(string(raw), "PROVE_SWITCH=on") {
		t.Errorf("missing controlled-rerun fields:\n%s", raw)
	}
	if checkOut, checkCode := runIssueArgs("check", "--project-root", root, proveTestID); checkCode != 0 {
		t.Errorf("check after controlled-rerun failed (exit %d):\n%s", checkCode, checkOut)
	}

	rootBad, fixBad, docBad := setupProveRepo(t, "test -f never-created\n")
	if out, code := runIssueArgs("prove", "--project-root", rootBad, proveTestID, "--cause", "C1", "--kind", "red-first", "--fix", fixBad, "--cmd", "sh probe.sh"); code != 1 || !strings.Contains(out, "refuted") {
		t.Errorf("failed fix run must refute cause: exit %d\n%s", code, out)
	}
	rawBad, _ := os.ReadFile(docBad)
	if !strings.Contains(string(rawBad), "status: refuted") {
		t.Errorf("record must hold status: refuted:\n%s", rawBad)
	}
	if _, code := runIssueArgs("prove", "--project-root", root, proveTestID, "--cause", "C1", "--kind", "controlled-rerun", "--fix", "HEAD", "--factor", "onlyname", "--cmd", "false"); code != 1 {
		t.Errorf("controlled-rerun with both runs failing must exit 1")
	}
}

func TestProve_UsageAndErrorCases(t *testing.T) {
	t.Parallel()
	root, fixSHA, _ := setupProveRepo(t, "true\n")
	rootCommit, err := gitexec.Default(root).Output(context.Background(), "rev-list", "--max-parents=0", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"prove"},
		{"prove", "--bogus"},
		{"prove", proveTestID, "--cause", "C1", "--kind", "red-first", "--cmd", "true"},
		{"prove", proveTestID, "--cause", "C1", "--kind", "controlled-rerun", "--cmd", "true"},
	} {
		if out, code := runIssueArgs(args...); code != 10 {
			t.Errorf("args %v: exit %d, want 10\n%s", args, code, out)
		}
	}
	for _, args := range [][]string{
		{"prove", "--project-root", root, "bad-id", "--cause", "C1", "--kind", "red-first", "--fix", fixSHA, "--cmd", "true"},
		{"prove", "--project-root", root, "2026-11-29-missing", "--cause", "C1", "--kind", "red-first", "--fix", fixSHA, "--cmd", "true"},
		{"prove", "--project-root", root, proveTestID, "--cause", "C9", "--kind", "red-first", "--fix", fixSHA, "--cmd", "true"},
		{"prove", "--project-root", root, proveTestID, "--cause", "C1", "--kind", "red-first", "--fix", "deadbeef", "--cmd", "true"},
		{"prove", "--project-root", root, proveTestID, "--cause", "C1", "--kind", "controlled-rerun", "--fix", "deadbeef", "--factor", "A=1", "--cmd", "true"},
		{"prove", "--project-root", root, proveTestID, "--cause", "C1", "--kind", "red-first", "--fix", strings.TrimSpace(rootCommit), "--cmd", "true"},
	} {
		if out, code := runIssueArgs(args...); code != 1 {
			t.Errorf("args %v: exit %d, want 1\n%s", args, code, out)
		}
	}
}

func TestProve_ErrorBranches(t *testing.T) {
	t.Parallel()

	t.Run("invalid_retro_yaml", func(t *testing.T) {
		t.Parallel()
		root, fixSHA, docPath := setupProveRepo(t, "true\n")
		if err := os.WriteFile(docPath, []byte("not-frontmatter\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, code := runIssueArgs("prove", "--project-root", root, proveTestID, "--cause", "C1", "--kind", "red-first", "--fix", fixSHA, "--cmd", "true"); code != 1 {
			t.Errorf("invalid retro yaml exit %d, want 1", code)
		}
	})

	t.Run("verifylock_acquire_error", func(t *testing.T) {
		t.Parallel()
		root, fixSHA, _ := setupProveRepo(t, "true\n")
		if err := os.MkdirAll(filepath.Join(root, ".git", "evolve-verify.lock"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, code := runIssueArgs("prove", "--project-root", root, proveTestID, "--cause", "C1", "--kind", "red-first", "--fix", fixSHA, "--cmd", "true"); code != 1 {
			t.Errorf("verifylock acquire error exit %d, want 1", code)
		}
	})

	t.Run("unborn_head", func(t *testing.T) {
		t.Parallel()
		root, fixSHA, _ := setupProveRepo(t, "true\n")
		if _, _, code, err := gitexec.Default(root).Capture(context.Background(), "checkout", "--orphan", "unborn"); err != nil || code != 0 {
			t.Fatalf("checkout --orphan failed: code=%d err=%v", code, err)
		}
		if _, code := runIssueArgs("prove", "--project-root", root, proveTestID, "--cause", "C1", "--kind", "red-first", "--fix", fixSHA, "--cmd", "true"); code != 1 {
			t.Errorf("unborn head exit %d, want 1", code)
		}
	})

	t.Run("revert_conflict", func(t *testing.T) {
		t.Parallel()
		repo := gittest.Fixture(t)
		docRel := "docs/incidents/" + proveTestID + ".md"
		doc := "---\nschema: incident-retro/1\nid: " + proveTestID + "\n" +
			"title: conflict\nwave: 194\n" +
			"window: {from: \"2026-11-29T08:00:00Z\", to: \"2026-11-29T20:00:00Z\"}\n" +
			"trigger: {kind: brake, step: A4, ev: src-01}\nstatus: scoped\nrecords: []\n" +
			"scope: {events: 0, mapped: 0, excluded: 0, unmapped: 0}\n" +
			"causes:\n  - id: C1\n    class: host-state-test\n    claim: \"c\"\n    status: hypothesis\n" +
			"    deciding_step: \"p\"\n    executing_step: \"b\"\n    ruled_out: [{alt: \"x\", ev: src-02}]\n---\n\n# conflict\n"
		repo.Write(docRel, doc)
		repo.Write("shared.txt", "v1\n")
		repo.Git("add", "-A")
		repo.Git("commit", "-q", "-m", "v1")
		repo.Write("shared.txt", "v2\n")
		repo.Git("add", "-A")
		repo.Git("commit", "-q", "-m", "v2")
		fixSHA := repo.Git("rev-parse", "HEAD")
		repo.Write("shared.txt", "v3\n")
		repo.Git("add", "-A")
		repo.Git("commit", "-q", "-m", "v3")
		if _, code := runIssueArgs("prove", "--project-root", repo.Dir, proveTestID, "--cause", "C1", "--kind", "red-first", "--fix", fixSHA, "--cmd", "grep -q v2 shared.txt"); code != 1 {
			t.Errorf("revert conflict exit %d, want 1", code)
		}
	})

	t.Run("write_prove_outcome_errors", func(t *testing.T) {
		t.Parallel()
		_, _, docPath := setupProveRepo(t, "true\n")
		raw, err := os.ReadFile(docPath)
		if err != nil {
			t.Fatal(err)
		}
		var out, errOut bytes.Buffer
		optsMissing := proveOptions{id: proveTestID, cause: "MISSING", kind: incidentkb.ProofRedFirst}
		if code := writeProveOutcome(optsMissing, docPath, raw, incidentkb.CauseConfirmed, nil, &out, &errOut); code != 1 {
			t.Errorf("missing cause exit %d, want 1", code)
		}
		optsValid := proveOptions{id: proveTestID, cause: "C1", kind: incidentkb.ProofRedFirst}
		blocker := filepath.Join(t.TempDir(), "blocker")
		if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		badPath := filepath.Join(blocker, "doc.md")
		if code := writeProveOutcome(optsValid, badPath, raw, incidentkb.CauseConfirmed, nil, &out, &errOut); code != 1 {
			t.Errorf("unwritable doc path exit %d, want 1", code)
		}
	})
}

func TestProve_StepErrorBranches(t *testing.T) {
	root, fixSHA, _ := setupProveRepo(t, "true\n")
	opts := proveOptions{root: root, id: proveTestID, cause: "C1", kind: incidentkb.ProofRedFirst, cmd: "true"}

	t.Run("mkdirtemp_error", func(t *testing.T) {
		t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
		if _, err := runProofStep(opts, 1, proveStep{commit: fixSHA}, incidentbundle.Limits{}); err == nil {
			t.Errorf("expected MkdirTemp error")
		}
	})

	t.Run("worktree_add_error", func(t *testing.T) {
		if _, err := runProofStep(opts, 1, proveStep{commit: "deadbeef"}, incidentbundle.Limits{}); err == nil {
			t.Errorf("expected worktree add error")
		}
	})

	t.Run("write_tree_error", func(t *testing.T) {
		realGit, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		binDir := t.TempDir()
		wrapper := filepath.Join(binDir, "git")
		script := "#!/bin/sh\nfor a in \"$@\"; do\n  if [ \"$a\" = \"write-tree\" ]; then\n    exit 1\n  fi\ndone\nexec " + realGit + " \"$@\"\n"
		if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		if _, err := runProofStep(opts, 1, proveStep{commit: fixSHA}, incidentbundle.Limits{}); err == nil {
			t.Errorf("expected write-tree error")
		}
	})

	t.Run("shell_exec_error", func(t *testing.T) {
		if _, err := runProofStep(opts, 1, proveStep{commit: fixSHA, env: []string{"BAD=a\x00b"}}, incidentbundle.Limits{}); err == nil {
			t.Errorf("expected shell exec error")
		}
	})

	t.Run("bundle_add_error", func(t *testing.T) {
		repo := gittest.Fixture(t)
		repo.Write("knowledge-base/incidents", "blocker\n")
		repo.Git("add", "-A")
		repo.Git("commit", "-q", "-m", "blocker")
		sha := repo.Git("rev-parse", "HEAD")
		badOpts := proveOptions{root: repo.Dir, id: proveTestID, cause: "C1", kind: incidentkb.ProofRedFirst, cmd: "true"}
		if _, err := runProofStep(badOpts, 1, proveStep{commit: sha}, incidentbundle.Limits{}); err == nil {
			t.Errorf("expected bundle AddBytes error")
		}
	})
}
