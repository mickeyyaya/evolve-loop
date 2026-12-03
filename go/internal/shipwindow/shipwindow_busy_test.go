package shipwindow

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestBusy_IsTrueOnlyWhileALiveHolderKeepsTheLease(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 11, 29, 1, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	opts := Options{Now: func() time.Time { return t0 }, OwnerPID: 4242, Alive: func(int) bool { return true }}
	if busy, err := Busy(dir, opts); busy || err != nil {
		t.Fatalf("no lease: busy %v err %v, want free", busy, err)
	}
	if _, err := Acquire(context.Background(), dir, opts); err != nil {
		t.Fatal(err)
	}

	if busy, err := Busy(dir, opts); !busy || err != nil {
		t.Errorf("live holder: busy %v err %v, want busy", busy, err)
	}
	dead := opts
	dead.Alive = func(int) bool { return false }
	if busy, err := Busy(dir, dead); busy || err != nil {
		t.Errorf("dead holder: busy %v err %v, want free", busy, err)
	}
	late := opts
	late.Now = func() time.Time { return t0.Add(DefaultTTL + time.Second) }
	if busy, err := Busy(dir, late); busy || err != nil {
		t.Errorf("lease past the TTL: busy %v err %v, want free", busy, err)
	}
}

func TestBusy_ACorruptLeaseIsFreeAndAnUnreadableLeaseIsAnError(t *testing.T) {
	t.Parallel()
	corrupt := t.TempDir()
	if err := os.WriteFile(PathIn(corrupt), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if busy, err := Busy(corrupt, Options{}); busy || err != nil {
		t.Errorf("corrupt lease: busy %v err %v, want free", busy, err)
	}
	unreadable := t.TempDir()
	if err := os.Mkdir(PathIn(unreadable), 0o755); err != nil {
		t.Fatal(err)
	}
	if busy, err := Busy(unreadable, Options{}); busy || err == nil {
		t.Errorf("unreadable lease: busy %v err %v, want an error", busy, err)
	}
}
