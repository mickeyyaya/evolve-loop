package main

import (
	"bytes"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/dossier"
)

func TestRunDossierPublish_RefusesWhileAnotherWriterHoldsThePlaneWriteLock(t *testing.T) {
	t.Parallel()
	r := planeWithAPendingCloseout(t, "main")
	head := r.Git("rev-parse", "HEAD")
	release, err := flock.Lock(flock.ShipLockPath(r.Dir))
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer

	held := runDossierPublish([]string{"--project-root", r.Dir}, &stdout, &stderr)
	release()

	if held != 1 || r.Git("rev-parse", "HEAD") != head {
		t.Fatalf("held publish: code=%d, head moved=%v; want 1 and no commit", held, r.Git("rev-parse", "HEAD") != head)
	}
	if pairs, _, lerr := dossier.ListPending(r.Dir); lerr != nil || len(pairs) != 1 {
		t.Fatalf("the pending pair was lost: %v, %v", pairs, lerr)
	}
	stdout.Reset()
	stderr.Reset()
	if free := runDossierPublish([]string{"--project-root", r.Dir}, &stdout, &stderr); free != 0 || r.Git("rev-parse", "HEAD") == head {
		t.Fatalf("the same publish without the lock held: code=%d stderr=%q; want 0 and a commit", free, stderr.String())
	}
}

func TestRunDossierSweep_RefusesWhileAnotherWriterHoldsThePlaneWriteLock(t *testing.T) {
	t.Parallel()
	r := planeWithOrphanPairAndHalfPair(t)
	head := r.Git("rev-parse", "HEAD")
	release, err := flock.Lock(flock.ShipLockPath(r.Dir))
	if err != nil {
		t.Fatal(err)
	}

	code, _, _ := runSweep(t, r.Dir)
	release()

	if code != 1 || r.Git("rev-parse", "HEAD") != head {
		t.Fatalf("held sweep: code=%d, head moved=%v; want 1 and no commit", code, r.Git("rev-parse", "HEAD") != head)
	}
	if free, _, _ := runSweep(t, r.Dir); free != 0 || r.Git("rev-parse", "HEAD") == head {
		t.Fatalf("the same sweep without the lock held: code=%d; want 0 and a commit", free)
	}
}
