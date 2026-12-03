package ship

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/shipjournal"
)

func TestProveBookkeeping_IsContentOnly(t *testing.T) {
	t.Parallel()
	root, run := initPushOnlyRepo(t)
	journaled := commitFile(t, root, run, "a.txt", "feat: shipped by a cycle")
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := appendShipJournal(root, shipjournal.Entry{SHA: journaled, Class: string(ClassManual)}); err != nil {
		t.Fatal(err)
	}
	closeout := commitFile(t, root, run, "knowledge-base/cycles/cycle-9.json", "dossier: cycle-9 closeout")
	touchesCode := commitFile(t, root, run, "b.txt", "dossier: cycle-8 closeout")

	got := ProveBookkeeping(context.Background(), root, []string{journaled, closeout, touchesCode})
	want := []string{journaled, touchesCode}
	if !slices.Equal(got, want) {
		t.Fatalf("not proven = %v, want %v", got, want)
	}
}

func TestProveBookkeeping_NoCommitsProvesNothingWrong(t *testing.T) {
	t.Parallel()
	root, _ := initPushOnlyRepo(t)
	if got := ProveBookkeeping(context.Background(), root, nil); len(got) != 0 {
		t.Fatalf("not proven = %v, want none", got)
	}
}
