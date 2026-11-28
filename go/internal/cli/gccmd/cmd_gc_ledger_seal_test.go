package gccmd

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/ledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
)

func seedSealLedger(t *testing.T, entries int) string {
	t.Helper()
	evolveDir := filepath.Join(t.TempDir(), ".evolve")
	if err := os.MkdirAll(evolveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	l := ledger.New(evolveDir)
	for i := 0; i < entries; i++ {
		if err := l.Append(context.Background(), core.LedgerEntry{Cycle: i, Role: "builder", Kind: "phase_complete", Message: fmt.Sprintf("entry-%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	return evolveDir
}

func TestSealLedger_EnforcesShadowSmallTamperedAndErrorPaths(t *testing.T) {
	t.Parallel()
	if got := LedgerSealMode("enforce", gc.Policy{LedgerSeal: "enforce"}); got != "enforce" {
		t.Errorf("LedgerSealMode = %q, want enforce", got)
	}
	if got := LedgerSealMode("shadow", gc.Policy{LedgerSeal: "enforce"}); got != "shadow" {
		t.Errorf("LedgerSealMode = %q, want shadow", got)
	}

	small := seedSealLedger(t, 6)
	var stderr bytes.Buffer
	SealLedger(small, "enforce", 3, &stderr)
	if stderr.Len() != 0 {
		t.Errorf("small ledger stderr = %q", stderr.String())
	}

	shadow := seedSealLedger(t, 12)
	stderr.Reset()
	SealLedger(shadow, "shadow", 3, &stderr)
	if !strings.Contains(stderr.String(), "[gc] shadow: the ledger holds 12 lines") {
		t.Errorf("shadow stderr = %q", stderr.String())
	}

	enforced := seedSealLedger(t, 12)
	stderr.Reset()
	SealLedger(enforced, "enforce", 3, &stderr)
	if !strings.Contains(stderr.String(), "[gc] enforce: sealed the ledger (keep=3) and deep-verified it") {
		t.Errorf("enforced stderr = %q", stderr.String())
	}

	broken := seedSealLedger(t, 12)
	if err := os.WriteFile(filepath.Join(broken, "ledger-segments"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	SealLedger(broken, "enforce", 3, &stderr)
	if !strings.Contains(stderr.String(), "[gc] WARN: ledger seal failed:") {
		t.Errorf("broken stderr = %q", stderr.String())
	}

	tampered := seedSealLedger(t, 12)
	live := filepath.Join(tampered, "ledger.jsonl")
	raw, err := os.ReadFile(live)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(live, bytes.Replace(raw, []byte("entry-11"), []byte("entry-XX"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	SealLedger(tampered, "enforce", 3, &stderr)
	if !strings.Contains(stderr.String(), "[gc] WARN: ledger sealed but deep verify FAILED:") {
		t.Errorf("tampered stderr = %q", stderr.String())
	}

	dirLedger := t.TempDir()
	if err := os.Mkdir(filepath.Join(dirLedger, "ledger.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	SealLedger(dirLedger, "enforce", 3, &stderr)
	if !strings.Contains(stderr.String(), "[gc] WARN: ledger seal skipped:") {
		t.Errorf("dirLedger stderr = %q", stderr.String())
	}
}
