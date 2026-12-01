package verifylock

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func failFlockWhen(t *testing.T, match func(how int) bool, err error) {
	t.Helper()
	real := flock
	flock = func(fd, how int) error {
		if match(how) {
			return err
		}
		return real(fd, how)
	}
	t.Cleanup(func() { flock = real })
}

func ageFile(t *testing.T, path string, age time.Duration) {
	t.Helper()
	past := time.Now().Add(-age)
	if err := os.Chtimes(path, past, past); err != nil {
		t.Fatal(err)
	}
}

func standingOf(t *testing.T, dir string) (*ticket, func()) {
	t.Helper()
	own, err := enqueue(dir)
	if err != nil {
		t.Fatal(err)
	}
	return own, own.remove
}

func TestStanding_AnAbandonedTemporaryTicketOlderThanAMinuteIsRemoved(t *testing.T) {
	dir := t.TempDir()
	own, done := standingOf(t, dir)
	defer done()
	stale := filepath.Join(dir, tempPrefix+"killed-before-rename")
	if err := os.WriteFile(stale, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ageFile(t, stale, 2*time.Minute)

	if _, _, err := own.sweepAndRank(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("a temporary ticket nobody holds and older than a minute must be removed: %v", err)
	}
}

func TestStanding_ALockedTemporaryTicketOlderThanAMinuteIsKept(t *testing.T) {
	dir := t.TempDir()
	own, done := standingOf(t, dir)
	defer done()
	live := filepath.Join(dir, tempPrefix+"peer-still-locking")
	f, err := os.OpenFile(live, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	ageFile(t, live, 2*time.Minute)

	if _, _, err := own.sweepAndRank(); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(live); err != nil {
		t.Errorf("a temporary ticket whose flock a live peer holds must stay: %v", err)
	}
}

func TestEnqueue_AFailedFlockLeavesNoTemporaryTicketAndReturnsTheError(t *testing.T) {
	dir := t.TempDir()
	boom := errors.New("flock boom")
	failFlockWhen(t, func(how int) bool { return how == syscall.LOCK_EX }, boom)

	got, err := enqueue(dir)

	if got != nil || !errors.Is(err, boom) {
		t.Fatalf("enqueue = %v, %v; want nil and the flock error", got, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("a failed enqueue must leave the folder empty, found %d entries", len(entries))
	}
}

func TestEnqueue_AFailedRenameLeavesNoTemporaryTicketAndReturnsTheError(t *testing.T) {
	dir := t.TempDir()
	boom := errors.New("rename boom")
	real := renameFile
	renameFile = func(string, string) error { return boom }
	t.Cleanup(func() { renameFile = real })

	got, err := enqueue(dir)

	if got != nil || !errors.Is(err, boom) {
		t.Fatalf("enqueue = %v, %v; want nil and the rename error", got, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("a failed enqueue must leave the folder empty, found %d entries", len(entries))
	}
}

func TestEnqueue_AReadOnlyFolderReturnsTheCreateError(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory modes")
	}

	got, err := enqueue(dir)

	if got != nil || err == nil {
		t.Fatalf("enqueue = %v, %v; want nil and an error", got, err)
	}
}

func TestAcquireAt_AFlockErrorOtherThanContentionAbortsTheAcquireAndRemovesTheTicket(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	boom := syscall.EIO
	failFlockWhen(t, func(how int) bool { return how == syscall.LOCK_EX|syscall.LOCK_NB }, boom)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	release, err := AcquireAt(ctx, lockPath, nil)

	if release != nil || !errors.Is(err, boom) {
		t.Fatalf("AcquireAt = %v, %v; want nil and EIO", release != nil, err)
	}
	if left := queueEntries(lockPath); len(left) != 0 {
		t.Errorf("an aborted acquire must remove its ticket: %v", left)
	}
}

func TestAcquireAt_AFailedHolderRecordWarnsAndStillGrantsTheLock(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	boom := errors.New("record boom")
	real := writeHolderRecord
	writeHolderRecord = func(*os.File, Claim) error { return boom }
	t.Cleanup(func() { writeHolderRecord = real })
	warn := &syncBuffer{}

	release, err := AcquireAt(context.Background(), lockPath, warn)

	if err != nil {
		t.Fatalf("a failed record must not fail the acquire: %v", err)
	}
	release()
	if !strings.Contains(warn.String(), "holder record not written") || !strings.Contains(warn.String(), "record boom") {
		t.Errorf("want a WARN naming the record failure; got %q", warn.String())
	}
}

func TestAcquireAt_AnUnusableLockLocationReturnsTheError(t *testing.T) {
	root := t.TempDir()
	blocker := filepath.Join(root, "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	asDir := filepath.Join(root, "dir")
	if err := os.Mkdir(asDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"parent is a file":      filepath.Join(blocker, "verify.lock"),
		"lock path is a folder": asDir,
	}
	for name, lockPath := range cases {
		release, err := AcquireAt(context.Background(), lockPath, nil)
		if release != nil || err == nil {
			t.Errorf("%s: AcquireAt = %v, %v; want nil and an error", name, release != nil, err)
		}
	}
}

func TestStanding_AMissingQueueFolderReturnsTheError(t *testing.T) {
	own := &ticket{dir: filepath.Join(t.TempDir(), "gone"), name: "x"}

	if _, _, err := own.sweepAndRank(); err == nil {
		t.Error("sweepAndRank on a missing folder must return the read error")
	}
}

func TestRemovedWhenAbandoned_AMissingFileIsNotRemoved(t *testing.T) {
	if removedWhenAbandoned(filepath.Join(t.TempDir(), "gone"), 0) {
		t.Error("a file that does not exist was not removed")
	}
}

func TestReadHolder_AMissingLockFileHasNoHolder(t *testing.T) {
	if _, ok := readHolder(filepath.Join(t.TempDir(), "gone")); ok {
		t.Error("a missing lock file has no holder record")
	}
}

func TestNotes_AnUnorderedWaiterNamesNoPositionAndAnEmptyLockNamesNoHolder(t *testing.T) {
	w := &waiter{lockPath: filepath.Join(t.TempDir(), "verify.lock")}

	if got := w.positionNote(); got != "" {
		t.Errorf("positionNote without a ticket = %q, want empty", got)
	}
	if got := w.holderNote(); got != "" {
		t.Errorf("holderNote without a record = %q, want empty", got)
	}
}

func TestRoundWait_RoundsBelowASecondToMillisecondsAndAboveToSeconds(t *testing.T) {
	if got := roundWait(1234567 * time.Nanosecond); got != 1*time.Millisecond {
		t.Errorf("roundWait(1.234567ms) = %s, want 1ms", got)
	}
	if got := roundWait(2600 * time.Millisecond); got != 3*time.Second {
		t.Errorf("roundWait(2.6s) = %s, want 3s", got)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestRecordHolder_ATruncateFailureAndAWriteFailureAreReturned(t *testing.T) {
	closed, err := os.CreateTemp(t.TempDir(), "lock")
	if err != nil {
		t.Fatal(err)
	}
	_ = closed.Close()
	if err := recordHolder(closed, Claim{}); err == nil {
		t.Error("recordHolder on a closed file must return the truncate error")
	}
	if err := encodeHolder(failingWriter{}, Claim{}); err == nil {
		t.Error("encodeHolder on a failing writer must return the write error")
	}
}
