package shipwindow

import (
	"context"
	"os"
	"testing"
)

func TestHeldBy_TrueOnlyForTheLiveOwnerOfTheWindow(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if HeldBy(dir, os.Getpid()) {
		t.Fatal("HeldBy on an empty window = true")
	}
	l, err := Acquire(context.Background(), dir, Options{OwnerPID: os.Getpid()})
	if err != nil {
		t.Fatal(err)
	}

	if !HeldBy(dir, os.Getpid()) {
		t.Error("HeldBy(owner) = false, want true")
	}
	if HeldBy(dir, os.Getpid()+1) || HeldBy(dir, 0) {
		t.Error("HeldBy matched a pid that does not own the window")
	}
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
	if HeldBy(dir, os.Getpid()) {
		t.Error("HeldBy after Release = true")
	}
}
