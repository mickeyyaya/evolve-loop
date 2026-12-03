package integration

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func withdrawableBranchRecord(branch string) DeliverableRecord {
	return DeliverableRecord{
		Source: SourceConsoleBranch,
		Wave:   ConsoleWave,
		Branch: branch,
		Commits: []CommitIdentity{{
			SHA:     sha('a'),
			BaseSHA: sha('b'),
			PatchID: sha('c'),
		}},
		Audit: AuditBinding{
			ArtifactSHA: fixtureArtifact,
			Class:       "docs-review",
		},
	}
}

func TestWithdrawBranchMovesLiveRecordToSupersededAndSecondAttemptRefuses(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	waveDir := WaveDir(root, ConsoleWave)
	rec := withdrawableBranchRecord("cl/unit")
	if _, err := WriteRecord(waveDir, rec); err != nil {
		t.Fatalf("WriteRecord: %v", err)
	}

	dest, err := WithdrawBranch(root, "cl/unit", "merged inside another unit", sha('e'))
	if err != nil {
		t.Fatalf("WithdrawBranch: %v", err)
	}
	wantDest := supersededRecordPath(waveDir, "cl/unit")
	if dest != wantDest {
		t.Errorf("dest = %q, want %q", dest, wantDest)
	}
	if _, ok := FindConsoleRecord(root, BranchRef("cl/unit")); ok {
		t.Error("live record still exists after withdrawal")
	}
	if set := ListRecords(root); len(set.Listed) != 0 || len(set.Failures) != 0 {
		t.Errorf("ListRecords = %+v, want empty listed and failures", set)
	}

	raw, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", dest, err)
	}
	var got supersededRecord
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if got.Reason != "merged inside another unit" || got.Landing != sha('e') || got.Record.Branch != "cl/unit" {
		t.Errorf("superseded record = %+v", got)
	}

	var refusal *Refusal
	if _, err := WithdrawBranch(root, "cl/unit", "second try", sha('f')); !errors.As(err, &refusal) || refusal.Branch != "cl/unit" {
		t.Fatalf("second WithdrawBranch = %v, want *Refusal for cl/unit", err)
	}
	afterRaw, err := os.ReadFile(dest)
	if err != nil || string(afterRaw) != string(raw) {
		t.Errorf("second refused withdrawal changed %s: err=%v", dest, err)
	}
}

func TestWithdrawBranchRejectsInvalidInputsAndPreservesLiveRecordOnError(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	waveDir := WaveDir(root, ConsoleWave)

	if _, err := WithdrawBranch(root, "  ", "reason", ""); err == nil {
		t.Error("blank branch succeeded, want error")
	}
	if _, err := WithdrawBranch(root, "cl/missing", "  ", ""); err == nil {
		t.Error("blank reason succeeded, want error")
	}

	var refusal *Refusal
	if _, err := WithdrawBranch(root, "cl/missing", "reason", ""); !errors.As(err, &refusal) || refusal.Branch != "cl/missing" {
		t.Errorf("missing branch = %v, want *Refusal", err)
	}

	corruptPath := BranchRecordPath(waveDir, "cl/corrupt")
	if err := os.MkdirAll(filepath.Dir(corruptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corruptPath, []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := WithdrawBranch(root, "cl/corrupt", "reason", ""); err == nil || errors.As(err, &refusal) {
		t.Errorf("corrupt record = %v, want non-refusal error", err)
	}

	livePath, err := WriteRecord(waveDir, withdrawableBranchRecord("cl/blocked"))
	if err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(waveDir, supersededDir)
	if err := os.WriteFile(blocker, []byte("not a dir"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := WithdrawBranch(root, "cl/blocked", "reason", ""); err == nil {
		t.Error("blocked superseded dir succeeded, want error")
	}
	if _, err := os.Stat(livePath); err != nil {
		t.Errorf("live record disappeared after failed write: %v", err)
	}
}

func TestWithdrawBranchFailsWhenLiveRecordCannotBeRemoved(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	waveDir := WaveDir(root, ConsoleWave)
	livePath, err := WriteRecord(waveDir, withdrawableBranchRecord("cl/unremovable"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(waveDir, supersededDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(waveDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(waveDir, 0o755) })

	var pathErr *fs.PathError
	if _, err := WithdrawBranch(root, "cl/unremovable", "reason", ""); !errors.Is(err, fs.ErrPermission) || !errors.As(err, &pathErr) || pathErr.Path != livePath {
		t.Fatalf("WithdrawBranch = %v, want permission error on %s", err, livePath)
	}
	if _, err := os.Stat(livePath); err != nil {
		t.Errorf("live record missing after remove error: %v", err)
	}
	if _, err := os.Stat(supersededRecordPath(waveDir, "cl/unremovable")); err != nil {
		t.Errorf("superseded record missing: %v", err)
	}
}
