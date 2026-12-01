package verifylock

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const helperModeEnv = "VERIFYLOCK_TEST_HELPER_MODE"

const helperPathEnv = "VERIFYLOCK_TEST_HELPER_PATH"

type syncBuffer struct {
	mu   sync.Mutex
	text string
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.text += string(p)
	return len(p), nil
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text
}

func TestMain(m *testing.M) {
	if mode := os.Getenv(helperModeEnv); mode != "" {
		runHelper(mode, os.Getenv(helperPathEnv))
	}
	os.Exit(m.Run())
}

func runHelper(mode, path string) {
	switch mode {
	case "lock":
		if _, err := AcquireAt(context.Background(), path, nil); err != nil {
			os.Exit(2)
		}
	case "ticket":
		if _, err := enqueue(path); err != nil {
			os.Exit(2)
		}
	}
	_, _ = os.Stdout.WriteString("ready\n")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	os.Exit(0)
}

func startHelper(t *testing.T, mode, path string) (kill func()) {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), helperModeEnv+"="+mode, helperPathEnv+"="+path)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	kill = func() {
		once.Do(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			_ = stdin.Close()
		})
	}
	t.Cleanup(kill)
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "ready" {
		t.Fatalf("helper %s did not become ready: %q %v", mode, line, err)
	}
	return kill
}

func fastPolls(t *testing.T, poll time.Duration) {
	t.Helper()
	prev := pollInterval
	pollInterval = poll
	t.Cleanup(func() { pollInterval = prev })
}

func fastNotes(t *testing.T, every time.Duration) {
	t.Helper()
	prevAfter, prevEvery := waitNoteAfter, renoteEvery
	waitNoteAfter, renoteEvery = every, every
	t.Cleanup(func() { waitNoteAfter, renoteEvery = prevAfter, prevEvery })
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for !cond() {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		case <-tick.C:
		}
	}
}

func queueEntries(lockPath string) []string {
	entries, err := os.ReadDir(queueDirFor(lockPath))
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), tempPrefix) {
			names = append(names, e.Name())
		}
	}
	return names
}

func mustAcquire(t *testing.T, lockPath string) func() {
	t.Helper()
	release, err := AcquireAt(context.Background(), lockPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	return release
}

type grant struct {
	release func()
	err     error
}

func acquireAsync(ctx context.Context, lockPath string, warn io.Writer) <-chan grant {
	out := make(chan grant, 1)
	go func() {
		release, err := AcquireAt(ctx, lockPath, warn)
		out <- grant{release, err}
	}()
	return out
}

func awaitGrant(t *testing.T, ch <-chan grant, within time.Duration) func() {
	t.Helper()
	select {
	case g := <-ch:
		if g.err != nil {
			t.Fatal(g.err)
		}
		return g.release
	case <-time.After(within):
		t.Fatalf("no grant within %s", within)
		return nil
	}
}

func TestAcquireAt_TheFirstWaiterGetsEachGrantFirst(t *testing.T) {
	fastPolls(t, 100*time.Millisecond)
	for round := 0; round < 20; round++ {
		lockPath := filepath.Join(t.TempDir(), "verify.lock")
		hold := mustAcquire(t, lockPath)
		order := make(chan string, 2)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		for _, name := range []string{"first", "second"} {
			name := name
			go func() {
				release, err := AcquireAt(ctx, lockPath, nil)
				if err != nil {
					order <- "error"
					return
				}
				order <- name
				release()
			}()
			if name == "first" {
				<-time.After(50 * time.Millisecond)
			}
		}
		<-time.After(70 * time.Millisecond)
		hold()
		got := <-order
		cancel()
		if got != "first" {
			t.Fatalf("round %d: %q got the grant before the waiter that came first", round, got)
		}
		<-order
	}
}

func TestAcquireAt_AWaiterTakesTheLockWithinASecondOfItsHolderProcessBeingKilled(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	kill := startHelper(t, "lock", lockPath)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	granted := acquireAsync(ctx, lockPath, nil)
	waitFor(t, "the waiter to take its ticket", func() bool { return len(queueEntries(lockPath)) == 1 })

	killedAt := time.Now()
	kill()
	release := awaitGrant(t, granted, time.Second)
	release()

	if took := time.Since(killedAt); took > time.Second {
		t.Fatalf("the waiter took %s to get the lock of a killed holder", took)
	}
}

func TestAcquireAt_ADeadWaitersTicketDoesNotBlockTheQueue(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	hold := mustAcquire(t, lockPath)
	kill := startHelper(t, "ticket", queueDirFor(lockPath))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	granted := acquireAsync(ctx, lockPath, nil)
	waitFor(t, "the waiter to queue behind the child ticket", func() bool { return len(queueEntries(lockPath)) == 2 })

	kill()
	hold()
	release := awaitGrant(t, granted, 2*time.Second)
	release()

	if left := queueEntries(lockPath); len(left) != 0 {
		t.Errorf("tickets left after the grant: %v", left)
	}
}

func TestAcquireAt_TheNoteGivesTheWaitTheQueuePositionAndTheHolderPid(t *testing.T) {
	fastNotes(t, 50*time.Millisecond)
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	hold := mustAcquire(t, lockPath)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	firstWarn, secondWarn := &syncBuffer{}, &syncBuffer{}
	first := acquireAsync(ctx, lockPath, firstWarn)
	waitFor(t, "the first ticket", func() bool { return len(queueEntries(lockPath)) == 1 })
	second := acquireAsync(ctx, lockPath, secondWarn)
	waitFor(t, "the second waiter's position note", func() bool {
		return strings.Contains(secondWarn.String(), "queue position 2 of 2")
	})

	note := secondWarn.String()
	hold()
	awaitGrant(t, first, 5*time.Second)()
	awaitGrant(t, second, 5*time.Second)()

	if !regexp.MustCompile(`waiting [0-9.]+m?s for the host verification lock`).MatchString(note) {
		t.Errorf("the note must give the wait; got %q", note)
	}
	if !strings.Contains(note, "holder pid "+strconv.Itoa(os.Getpid())) {
		t.Errorf("the note must give the holder pid %d from the record; got %q", os.Getpid(), note)
	}
	if !strings.Contains(firstWarn.String(), "queue position 1 of 2") {
		t.Errorf("the first waiter must read position 1 of 2; got %q", firstWarn.String())
	}
}

func TestAcquireAt_ACancelledWaiterRemovesItsTicketAndReturnsTheContextError(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	hold := mustAcquire(t, lockPath)
	defer hold()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	_, err := AcquireAt(ctx, lockPath, nil)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the context error", err)
	}
	if left := queueEntries(lockPath); len(left) != 0 {
		t.Errorf("a cancelled waiter left tickets: %v", left)
	}
}

func TestAcquireAt_TheGrantRemovesTheWaitersOwnTicket(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")

	release := mustAcquire(t, lockPath)
	defer release()

	if left := queueEntries(lockPath); len(left) != 0 {
		t.Errorf("the holder still has tickets: %v", left)
	}
}

func TestAcquireAt_TheQueueFolderIsGoneAfterTheLastTicketLeavesByGrantOrByCancel(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	mustAcquire(t, lockPath)()
	if _, err := os.Stat(queueDirFor(lockPath)); !os.IsNotExist(err) {
		t.Errorf("queue folder after a grant and release: stat = %v, want it gone", err)
	}

	hold := mustAcquire(t, lockPath)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := AcquireAt(ctx, lockPath, nil); err == nil {
		t.Fatal("a waiter behind a holder must end with its context error")
	}
	hold()

	if _, err := os.Stat(queueDirFor(lockPath)); !os.IsNotExist(err) {
		t.Errorf("queue folder after a cancelled wait: stat = %v, want it gone", err)
	}
}

func TestAcquireAt_ATicketStaysWhileAPeerWaitsSoTheFolderIsNotRemovedUnderIt(t *testing.T) {
	fastPolls(t, 20*time.Millisecond)
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	hold := mustAcquire(t, lockPath)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	first := acquireAsync(ctx, lockPath, nil)
	waitFor(t, "the first ticket", func() bool { return len(queueEntries(lockPath)) == 1 })
	shortCtx, shortCancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer shortCancel()
	if _, err := AcquireAt(shortCtx, lockPath, nil); err == nil {
		t.Fatal("the second waiter must end with its context error")
	}

	if got := queueEntries(lockPath); len(got) != 1 {
		t.Errorf("tickets after the second waiter left = %v, want the first waiter's ticket kept", got)
	}
	hold()
	awaitGrant(t, first, 5*time.Second)()
}

func TestAcquireAt_AFolderRemovedBetweenItsCreateAndTheTicketIsCreatedAgain(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	real := mkdirAll
	calls := 0
	mkdirAll = func(path string, perm os.FileMode) error {
		calls++
		err := real(path, perm)
		if calls == 1 {
			_ = os.Remove(path)
		}
		return err
	}
	t.Cleanup(func() { mkdirAll = real })
	warn := &syncBuffer{}

	release, err := AcquireAt(context.Background(), lockPath, warn)
	if err != nil {
		t.Fatal(err)
	}
	release()

	if calls < 2 || strings.Contains(warn.String(), "is unusable") {
		t.Errorf("mkdir calls = %d, warn = %q, want a second create and no unordered fallback", calls, warn.String())
	}
}

func TestAcquireAt_AnUnwritableQueueFolderFallsBackToTheUnorderedSerializedPollWithOneWarn(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	queuePath := queueDirFor(lockPath)
	if err := os.WriteFile(queuePath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	hold := mustAcquire(t, lockPath)
	warn := &syncBuffer{}
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()

	_, err := AcquireAt(ctx, lockPath, warn)

	if err == nil {
		t.Fatal("a waiter behind a holder must not take the lock because its queue folder is unusable")
	}
	if got := strings.Count(warn.String(), "is unusable"); got != 1 || !strings.Contains(warn.String(), queuePath) {
		t.Errorf("want one WARN naming %s; got %q", queuePath, warn.String())
	}
	hold()
	release, err := AcquireAt(context.Background(), lockPath, nil)
	if err != nil {
		t.Fatalf("the unordered poll must still take a free lock: %v", err)
	}
	release()
}

func TestAcquireAt_AWaiterWhoseTicketVanishesFallsBackAndStillGetsTheLock(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	hold := mustAcquire(t, lockPath)
	warn := &syncBuffer{}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	granted := acquireAsync(ctx, lockPath, warn)
	waitFor(t, "the ticket", func() bool { return len(queueEntries(lockPath)) == 1 })

	if err := os.Remove(filepath.Join(queueDirFor(lockPath), queueEntries(lockPath)[0])); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the fallback WARN", func() bool { return strings.Contains(warn.String(), "missing") })
	hold()
	awaitGrant(t, granted, 2*time.Second)()
}

func TestAcquireAt_TheHolderRecordNamesThePidAndIsClearedAtRelease(t *testing.T) {
	lockPath := filepath.Join(t.TempDir(), "verify.lock")
	before := time.Now().Add(-time.Second)

	release := mustAcquire(t, lockPath)
	rec, held := readHolder(lockPath)
	release()
	_, after := readHolder(lockPath)

	if !held || rec.PID != os.Getpid() || rec.StartedAt.Before(before) || rec.Source != "" || rec.Cycle != 0 {
		t.Errorf("record = %+v (found %t), want this pid, a start time of now and an empty source and cycle", rec, held)
	}
	if after {
		t.Error("the record must be cleared at the release")
	}
}

func TestQueueDir_IsTheFolderThatTheSandboxGrantsBesideTheLockFile(t *testing.T) {
	lock := filepath.Join("hub", "evolve-verify.lock")

	if got, want := QueueDir(lock), filepath.Join("hub", "evolve-verify.queue"); got != want || got != queueDirFor(lock) {
		t.Errorf("QueueDir = %q, want %q and the folder that waiters use", got, want)
	}
}

func TestQueueDirFor_IsTheFolderBesideTheLockFile(t *testing.T) {
	got := queueDirFor(filepath.Join("hub", "evolve-verify.lock"))

	if want := filepath.Join("hub", "evolve-verify.queue"); got != want {
		t.Errorf("queueDirFor = %q, want %q", got, want)
	}
}

func TestStanding_ATicketUnderATemporaryNameIsNotAPeer(t *testing.T) {
	dir := t.TempDir()
	own, err := enqueue(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer own.remove()
	stranger := filepath.Join(dir, tempPrefix+"not-yet-renamed")
	if err := os.WriteFile(stranger, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	position, length, err := own.sweepAndRank()

	if err != nil || position != 1 || length != 1 {
		t.Errorf("standing = %d of %d (%v), want 1 of 1", position, length, err)
	}
	if _, statErr := os.Stat(stranger); statErr != nil {
		t.Errorf("a ticket still under its temporary name must not be removed as dead: %v", statErr)
	}
}
