package integration

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
)

type flushWorld struct {
	origin, plane, other *gittest.Repo
	repo                 Repo
}

func newFlushWorld(t *testing.T) flushWorld {
	t.Helper()
	seed := gittest.Fixture(t)
	seed.Write("a.txt", "base\n")
	seed.Write("x.json", "{\"k\":1}\n")
	seed.Git("add", "-A")
	seed.Git("commit", "-q", "-m", "seed")
	origin := gittest.Bare(t)
	seed.Git("push", "-q", origin.Dir, "main")
	plane := gittest.Clone(t, origin.Dir)
	other := gittest.Clone(t, origin.Dir)
	return flushWorld{origin: origin, plane: plane, other: other, repo: Repo{Dir: plane.Dir, Git: SysGit()}}
}

func (w flushWorld) mergeOnOrigin(rel, body string) {
	w.other.Write(rel, body)
	w.other.Git("add", "-A")
	w.other.Git("commit", "-q", "-m", "lane lands "+rel)
	w.other.Git("push", "-q", "origin", "main")
}

func (w flushWorld) closeout(cycle int) string {
	base := fmt.Sprintf("knowledge-base/cycles/cycle-%d", cycle)
	w.plane.Write(base+".json", "{}\n")
	w.plane.Write(base+".md", "# closeout\n")
	w.plane.Git("add", "-A")
	w.plane.Git("commit", "-q", "-m", fmt.Sprintf("dossier: cycle-%d closeout", cycle))
	return w.plane.Git("rev-parse", "HEAD")
}

func (w flushWorld) localCommit(rel, body, subject string) string {
	w.plane.Write(rel, body)
	w.plane.Git("add", "-A")
	w.plane.Git("commit", "-q", "-m", subject)
	return w.plane.Git("rev-parse", "HEAD")
}

type subjectProver struct {
	repo  Repo
	calls int
}

func (p *subjectProver) ProveBookkeeping(ctx context.Context, shas []string) []string {
	p.calls++
	var bad []string
	for _, sha := range shas {
		subject, err := p.repo.Git(ctx, p.repo.Dir, "", "log", "-1", "--format=%s", sha)
		if err != nil || !strings.HasPrefix(strings.TrimSpace(subject), "dossier: cycle-") {
			bad = append(bad, sha)
		}
	}
	return bad
}

type gitPusher struct {
	repo  Repo
	calls int
	fail  error
	hook  func()
}

func (p *gitPusher) PushLocalOnly(ctx context.Context) error {
	p.calls++
	if p.hook != nil {
		p.hook()
	}
	if p.fail != nil {
		return p.fail
	}
	_, err := p.repo.Git(ctx, p.repo.Dir, "", "push", "origin", "main")
	return err
}

type lockLog struct {
	acquired, released int
	err                error
}

func (l *lockLog) lock(context.Context) (func(), error) {
	if l.err != nil {
		return nil, l.err
	}
	l.acquired++
	return func() { l.released++ }, nil
}

func (w flushWorld) plan(prover BookkeepingProver, pusher PlanePusher, lock *lockLog) FlushingPlane {
	return FlushingPlane{Repo: w.repo, Next: PlaneOf(w.repo), Prover: prover, Push: pusher, Lock: lock.lock}
}

func (w flushWorld) head() string { return w.plane.Git("rev-parse", "HEAD") }

func (w flushWorld) rebaseStateExists(t *testing.T) bool {
	t.Helper()
	for _, dir := range []string{"rebase-merge", "rebase-apply"} {
		if _, err := os.Stat(filepath.Join(w.plane.Dir, ".git", dir)); err == nil {
			return true
		}
	}
	return false
}

func TestFlushingPlane_ADivergedPlaneWithACloseoutEndsEqualToOrigin(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	locks := &lockLog{}
	prover, pusher := &subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}

	out, err := w.plan(prover, pusher, locks).Sync(context.Background())
	if err != nil || out != SyncCurrent {
		t.Fatalf("Sync = %q, %v; want current", out, err)
	}
	if got, want := w.plane.Git("rev-parse", "main"), w.origin.Git("rev-parse", "main"); got != want {
		t.Fatalf("plane main %s != origin main %s", got, want)
	}
	if n := strings.Count(w.origin.Git("log", "--format=%s", "main"), "dossier: cycle-7 closeout"); n != 1 {
		t.Fatalf("origin holds the closeout %d times, want 1", n)
	}
	if raw, _ := os.ReadFile(filepath.Join(w.plane.Dir, "a.txt")); string(raw) != "from lane\n" {
		t.Fatalf("plane a.txt = %q", raw)
	}
	if _, err := os.Stat(filepath.Join(w.plane.Dir, "knowledge-base/cycles/cycle-7.json")); err != nil {
		t.Fatalf("the closeout file is gone: %v", err)
	}
	if status := w.plane.Git("status", "--porcelain"); status != "" || w.rebaseStateExists(t) {
		t.Fatalf("plane is not clean: %q", status)
	}
	if locks.acquired != 1 || locks.released != 1 {
		t.Fatalf("lock acquired %d released %d, want 1 and 1", locks.acquired, locks.released)
	}
}

func TestFlushingPlane_ReleasesThePlaneLockItTookExactlyOnce(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	taken, released := 0, 0
	var lock PlaneLock = func(context.Context) (func(), error) {
		taken++
		return func() { released++ }, nil
	}
	p := FlushingPlane{Repo: w.repo, Next: PlaneOf(w.repo), Prover: &subjectProver{repo: w.repo}, Push: &gitPusher{repo: w.repo}, Lock: lock}

	if out, err := p.Sync(context.Background()); err != nil || out != SyncCurrent {
		t.Fatalf("Sync = %q, %v; want current", out, err)
	}
	if taken != 1 || released != 1 {
		t.Fatalf("lock taken %d and released %d times, want once each", taken, released)
	}
}

func TestFlushingPlane_TwoCloseoutsFlushInTheirOriginalOrder(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.closeout(8)
	w.mergeOnOrigin("a.txt", "from lane\n")
	if _, err := w.plan(&subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}, &lockLog{}).Sync(context.Background()); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	subjects := strings.Fields(strings.ReplaceAll(w.origin.Git("log", "--format=%s", "-3", "main"), " ", "_"))
	want := []string{"dossier:_cycle-8_closeout", "dossier:_cycle-7_closeout", "lane_lands_a.txt"}
	if !slices.Equal(subjects, want) {
		t.Fatalf("origin log = %v, want %v", subjects, want)
	}
}

func TestFlushingPlane_ANonBookkeepingLocalCommitRefusesBeforeAnyRebase(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	closeout := w.closeout(7)
	code := w.localCommit("b.txt", "code\n", "feat: local code")
	w.mergeOnOrigin("a.txt", "from lane\n")
	before := w.head()
	locks := &lockLog{}
	pusher := &gitPusher{repo: w.repo}

	_, err := w.plan(&subjectProver{repo: w.repo}, pusher, locks).Sync(context.Background())
	var refusal *NotBookkeepingError
	if !errors.Is(err, ErrNotBookkeeping) || !errors.As(err, &refusal) {
		t.Fatalf("err = %v, want ErrNotBookkeeping", err)
	}
	if !slices.Equal(refusal.SHAs, []string{code}) || slices.Contains(refusal.SHAs, closeout) {
		t.Fatalf("refused SHAs = %v, want only %s", refusal.SHAs, code)
	}
	if w.head() != before || w.rebaseStateExists(t) || pusher.calls != 0 {
		t.Fatalf("the plane moved or pushed: head %s -> %s, pushes %d", before, w.head(), pusher.calls)
	}
	if locks.released != locks.acquired {
		t.Fatalf("lock leaked: %d acquired, %d released", locks.acquired, locks.released)
	}
}

func TestFlushingPlane_ARebaseConflictAbortsAndLeavesThePlaneAsItWas(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.localCommit("x.json", "{\"k\":2}\n", "dossier: cycle-9 closeout")
	w.mergeOnOrigin("x.json", "{\"k\":3}\n")
	before := w.head()
	pusher := &gitPusher{repo: w.repo}

	_, err := w.plan(&subjectProver{repo: w.repo}, pusher, &lockLog{}).Sync(context.Background())
	if !errors.Is(err, ErrFlushConflict) {
		t.Fatalf("err = %v, want ErrFlushConflict", err)
	}
	if w.head() != before || w.rebaseStateExists(t) || w.plane.Git("status", "--porcelain") != "" || pusher.calls != 0 {
		t.Fatalf("the plane is not as it was: head %s -> %s", before, w.head())
	}
}

func TestFlushingPlane_APushRefusalLeavesTheRebasedCommitsAhead(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	pusher := &gitPusher{repo: w.repo, fail: errors.New("hook declined")}

	_, err := w.plan(&subjectProver{repo: w.repo}, pusher, &lockLog{}).Sync(context.Background())
	if !errors.Is(err, ErrFlushPushRefused) || errors.Is(err, ErrOriginMovedAgain) {
		t.Fatalf("err = %v, want ErrFlushPushRefused only", err)
	}
	if out, serr := SyncToOrigin(context.Background(), w.repo); serr != nil || out != SyncAhead {
		t.Fatalf("after the refusal SyncToOrigin = %q, %v; want ahead", out, serr)
	}
	if base := w.plane.Git("merge-base", "main", "origin/main"); base != w.plane.Git("rev-parse", "origin/main") {
		t.Fatalf("the rebased commits do not sit on origin/main")
	}
}

func TestFlushingPlane_OriginMovingAgainRaisesOriginMovedWithOnePush(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	pusher := &gitPusher{repo: w.repo, fail: ErrOriginMovedAgain}

	_, err := w.plan(&subjectProver{repo: w.repo}, pusher, &lockLog{}).Sync(context.Background())
	if !errors.Is(err, ErrOriginMovedAgain) || errors.Is(err, ErrFlushPushRefused) {
		t.Fatalf("err = %v, want ErrOriginMovedAgain only", err)
	}
	if pusher.calls != 1 {
		t.Fatalf("pushes = %d, want exactly 1", pusher.calls)
	}
}

func TestFlushingPlane_ADirtyTrackedTreeIsBusyAndNothingMoves(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("b.txt", "from lane\n")
	w.plane.Write("x.json", "{\"k\":9}\n")
	before := w.head()
	prover, pusher := &subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}

	_, err := w.plan(prover, pusher, &lockLog{}).Sync(context.Background())
	if !errors.Is(err, ErrPlaneBusy) {
		t.Fatalf("err = %v, want ErrPlaneBusy", err)
	}
	if raw, _ := os.ReadFile(filepath.Join(w.plane.Dir, "x.json")); string(raw) != "{\"k\":9}\n" {
		t.Fatalf("the live edit was touched: %q", raw)
	}
	if w.head() != before || prover.calls != 0 || pusher.calls != 0 {
		t.Fatalf("moved or called a port: prover %d pusher %d", prover.calls, pusher.calls)
	}
}

func TestFlushingPlane_AWriteBetweenTheCheckAndTheRebaseIsRefusedNotStashed(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("b.txt", "from lane\n")
	dirtying := &dirtyingProver{subjectProver: subjectProver{repo: w.repo}, write: func() { w.plane.Write("x.json", "{\"k\":9}\n") }}

	_, err := w.plan(dirtying, &gitPusher{repo: w.repo}, &lockLog{}).Sync(context.Background())
	if !errors.Is(err, ErrFlushRebaseFailed) || errors.Is(err, ErrPlaneBusy) {
		t.Fatalf("err = %v, want ErrFlushRebaseFailed only", err)
	}
	if raw, _ := os.ReadFile(filepath.Join(w.plane.Dir, "x.json")); string(raw) != "{\"k\":9}\n" || w.rebaseStateExists(t) {
		t.Fatalf("the live edit was lost or a rebase state remains: %q", raw)
	}
}

type dirtyingProver struct {
	subjectProver
	write func()
}

func (p *dirtyingProver) ProveBookkeeping(ctx context.Context, shas []string) []string {
	p.write()
	return p.subjectProver.ProveBookkeeping(ctx, shas)
}

func TestFlushingPlane_ALockThatCannotBeTakenIsBusyAndNothingRuns(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	before := w.head()
	prover, pusher := &subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}

	_, err := w.plan(prover, pusher, &lockLog{err: errors.New("held")}).Sync(context.Background())
	if !errors.Is(err, ErrPlaneBusy) || w.head() != before || prover.calls != 0 || pusher.calls != 0 {
		t.Fatalf("err = %v, head moved %v", err, w.head() != before)
	}
}

func TestFlushingPlane_APlaneWithoutALockPortRefusesLoudly(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	p := FlushingPlane{Repo: w.repo, Next: PlaneOf(w.repo), Prover: &subjectProver{repo: w.repo}, Push: &gitPusher{repo: w.repo}}
	if _, err := p.Sync(context.Background()); !errors.Is(err, ErrPlaneBusy) {
		t.Fatalf("err = %v, want ErrPlaneBusy", err)
	}
}

func TestFlushingPlane_AnAheadPlaneAfterAFlushIsRefused(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	silent := PlanePusherFunc(func(context.Context) error { return nil })

	_, err := w.plan(&subjectProver{repo: w.repo}, silent, &lockLog{}).Sync(context.Background())
	if !errors.Is(err, ErrAheadAfterFlush) {
		t.Fatalf("err = %v, want ErrAheadAfterFlush", err)
	}
}

func TestFlushingPlane_APlaneThatIsOnlyAheadStaysAllowed(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	prover, pusher := &subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}
	out, err := w.plan(prover, pusher, &lockLog{}).Sync(context.Background())
	if err != nil || out != SyncAhead || prover.calls != 0 || pusher.calls != 0 {
		t.Fatalf("Sync = %q, %v, calls %d/%d; want ahead without a flush", out, err, prover.calls, pusher.calls)
	}
}

func TestFlushingPlane_CurrentAndMovedPlanesCallNoPort(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	prover, pusher, locks := &subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}, &lockLog{}
	plane := w.plan(prover, pusher, locks)
	if out, err := plane.Sync(context.Background()); err != nil || out != SyncCurrent {
		t.Fatalf("current: %q, %v", out, err)
	}
	w.mergeOnOrigin("a.txt", "from lane\n")
	if out, err := plane.Sync(context.Background()); err != nil || out != SyncMoved {
		t.Fatalf("moved: %q, %v", out, err)
	}
	if prover.calls+pusher.calls+locks.acquired != 0 {
		t.Fatalf("ports called: prover %d pusher %d lock %d", prover.calls, pusher.calls, locks.acquired)
	}
}

func TestFlushingPlane_ASyncErrorOfTheInnerPlanePassesThrough(t *testing.T) {
	t.Parallel()
	boom := errors.New("fetch down")
	p := FlushingPlane{Next: PlaneSyncFunc(func(context.Context) (SyncOutcome, error) { return "", boom })}
	if _, err := p.Sync(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the inner error", err)
	}
}

func TestPlanePusherFunc_CallsTheFunction(t *testing.T) {
	t.Parallel()
	called := false
	var port PlanePusher = PlanePusherFunc(func(context.Context) error { called = true; return nil })
	if err := port.PushLocalOnly(context.Background()); err != nil || !called {
		t.Fatalf("err = %v, called %v", err, called)
	}
}

func TestBookkeepingProverFunc_CallsTheFunction(t *testing.T) {
	t.Parallel()
	var port BookkeepingProver = BookkeepingProverFunc(func(_ context.Context, shas []string) []string { return shas })
	if got := port.ProveBookkeeping(context.Background(), []string{"a"}); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("got %v", got)
	}
}

func TestNotBookkeepingError_UnwrapsToTheSentinel(t *testing.T) {
	t.Parallel()
	err := error(&NotBookkeepingError{SHAs: []string{"a"}})
	if !errors.Is(err, ErrNotBookkeeping) {
		t.Fatal("NotBookkeepingError does not unwrap to ErrNotBookkeeping")
	}
}

func TestFlushingPlane_APlaneOnAnotherBranchIsBusyAndNothingMoves(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	w.plane.Git("checkout", "-q", "-b", "side")
	before := w.head()
	prover := &subjectProver{repo: w.repo}

	_, err := w.plan(prover, &gitPusher{repo: w.repo}, &lockLog{}).Sync(context.Background())
	if !errors.Is(err, ErrPlaneBusy) || w.head() != before || prover.calls != 0 {
		t.Fatalf("err = %v, head moved %v, prover calls %d", err, w.head() != before, prover.calls)
	}
}

func TestFlushingPlane_ARebaseAlreadyInProgressIsBusy(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	if err := os.Mkdir(filepath.Join(w.plane.Dir, ".git", "rebase-merge"), 0o755); err != nil {
		t.Fatal(err)
	}
	prover := &subjectProver{repo: w.repo}

	_, err := w.plan(prover, &gitPusher{repo: w.repo}, &lockLog{}).Sync(context.Background())
	if !errors.Is(err, ErrPlaneBusy) || prover.calls != 0 {
		t.Fatalf("err = %v, prover calls %d; want ErrPlaneBusy", err, prover.calls)
	}
}

var errInjectedGit = errors.New("injected git failure")

var errStateRead = errors.New("injected rebase state read failure")

func failingGit(verb string) GitFunc {
	return failingGitWhen(func(args []string) bool { return args[0] == verb })
}

func failingGitWhen(match func(args []string) bool) GitFunc {
	real := SysGit()
	return func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		if len(args) > 0 && match(args) {
			return "", errInjectedGit
		}
		return real(ctx, dir, stdin, args...)
	}
}

func TestFlushingPlane_AGitReadThatFailsRefusesBeforeAnyChange(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		verb     string
		wantBusy bool
	}{
		{verb: "symbolic-ref", wantBusy: true},
		{verb: "status", wantBusy: true},
		{verb: "rev-parse", wantBusy: true},
		{verb: "rev-list", wantBusy: false},
	} {
		t.Run(tc.verb, func(t *testing.T) {
			t.Parallel()
			w := newFlushWorld(t)
			w.closeout(7)
			w.mergeOnOrigin("a.txt", "from lane\n")
			before := w.head()
			pusher := &gitPusher{repo: w.repo}
			plane := w.plan(&subjectProver{repo: w.repo}, pusher, &lockLog{})
			plane.Repo = Repo{Dir: w.plane.Dir, Git: failingGit(tc.verb)}

			_, err := plane.Sync(context.Background())
			if !errors.Is(err, errInjectedGit) || errors.Is(err, ErrPlaneBusy) != tc.wantBusy || w.head() != before || pusher.calls != 0 {
				t.Fatalf("err = %v, busy %v, want busy %v", err, errors.Is(err, ErrPlaneBusy), tc.wantBusy)
			}
		})
	}
}

func TestFlushingPlane_AQuietPlaneIsNotRebasing(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	plane := FlushingPlane{Repo: w.repo}
	rebasing, err := plane.rebaseState(context.Background())
	if err != nil || rebasing {
		t.Fatalf("a quiet plane reads as rebasing = %v, %v", rebasing, err)
	}
}

func TestNotBookkeepingError_TheMessageCarriesTheSHAs(t *testing.T) {
	t.Parallel()
	if msg := (&NotBookkeepingError{SHAs: []string{"abc", "def"}}).Error(); len(msg) <= len(ErrNotBookkeeping.Error()) {
		t.Fatalf("the message %q does not carry the SHAs", msg)
	}
}

func TestFlushingPlane_AGitRebaseFailureWithNoRebaseStateIsItsOwnError(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	before := w.head()
	pusher := &gitPusher{repo: w.repo}
	plane := w.plan(&subjectProver{repo: w.repo}, pusher, &lockLog{})
	plane.Repo = Repo{Dir: w.plane.Dir, Git: failingGit("rebase")}

	_, err := plane.Sync(context.Background())
	if !errors.Is(err, ErrFlushRebaseFailed) || errors.Is(err, ErrPlaneBusy) || errors.Is(err, ErrFlushConflict) {
		t.Fatalf("err = %v, want ErrFlushRebaseFailed only", err)
	}
	if w.head() != before || pusher.calls != 0 {
		t.Fatalf("the plane moved or pushed: pushes %d", pusher.calls)
	}
}

func TestFlushingPlane_AnUntrackedFileDoesNotBlockTheFlush(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	w.plane.Write("scratch/notes.tmp", "a live lane left this\n")

	out, err := w.plan(&subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}, &lockLog{}).Sync(context.Background())
	if err != nil || out != SyncCurrent {
		t.Fatalf("Sync = %q, %v; want current", out, err)
	}
	if raw, rerr := os.ReadFile(filepath.Join(w.plane.Dir, "scratch/notes.tmp")); rerr != nil || string(raw) != "a live lane left this\n" {
		t.Fatalf("the untracked file was touched: %q, %v", raw, rerr)
	}
}

type sequencedPlane struct {
	first PlaneSync
	then  error
	calls int
}

func (s *sequencedPlane) Sync(ctx context.Context) (SyncOutcome, error) {
	s.calls++
	if s.calls == 1 {
		return s.first.Sync(ctx)
	}
	return "", s.then
}

func TestFlushingPlane_AFailedSyncAfterTheFlushSurfacesItsError(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	boom := errors.New("fetch down after the push")
	plane := w.plan(&subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}, &lockLog{})
	plane.Next = &sequencedPlane{first: PlaneOf(w.repo), then: boom}

	_, err := plane.Sync(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the error of the post-flush sync", err)
	}
	if got, want := w.plane.Git("rev-parse", "main"), w.origin.Git("rev-parse", "main"); got != want {
		t.Fatalf("the push did not land: plane %s origin %s", got, want)
	}
}

func TestFlushingPlane_ABusyRefusalCarriesTheGitCauseAndAnUnexplainedOneStillNamesTheSentinel(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	w.plane.Write("x.json", "{\"k\":9}\n")
	_, err := w.plan(&subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}, &lockLog{}).Sync(context.Background())
	if !errors.Is(err, ErrPlaneBusy) || errors.Is(err, errInjectedGit) {
		t.Fatalf("a dirty tree: err = %v, want ErrPlaneBusy with no git cause", err)
	}
}

func TestFlushingPlane_AConflictCarriesTheRebaseErrorAndAFailedAbort(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.localCommit("x.json", "{\"k\":2}\n", "dossier: cycle-9 closeout")
	w.mergeOnOrigin("x.json", "{\"k\":3}\n")
	plane := w.plan(&subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}, &lockLog{})
	plane.Repo = Repo{Dir: w.plane.Dir, Git: failingGitWhen(func(args []string) bool { return args[0] == "rebase" && slices.Contains(args, "--abort") })}

	_, err := plane.Sync(context.Background())
	var rebaseErr *GitError
	if !errors.Is(err, ErrFlushConflict) || !errors.Is(err, errInjectedGit) || !errors.As(err, &rebaseErr) || rebaseErr.Args[0] != "rebase" {
		t.Fatalf("err = %v, want the conflict with the rebase error and the abort error", err)
	}
}

func TestFlushingPlane_ARebaseFailureCarriesItsGitCause(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	plane := w.plan(&subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}, &lockLog{})
	plane.Repo = Repo{Dir: w.plane.Dir, Git: failingGit("rebase")}

	_, err := plane.Sync(context.Background())
	if !errors.Is(err, ErrFlushRebaseFailed) || !errors.Is(err, errInjectedGit) {
		t.Fatalf("err = %v, want ErrFlushRebaseFailed with the git cause", err)
	}
}

func TestFlushingPlane_ARebaseStateReadThatFailsAfterAFailedRebaseCarriesBothCauses(t *testing.T) {
	t.Parallel()
	w := newFlushWorld(t)
	w.closeout(7)
	w.mergeOnOrigin("a.txt", "from lane\n")
	rebased := false
	real := SysGit()
	plane := w.plan(&subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}, &lockLog{})
	plane.Repo = Repo{Dir: w.plane.Dir, Git: func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		switch {
		case args[0] == "rebase" && !slices.Contains(args, "--abort"):
			rebased = true
			return "", errInjectedGit
		case rebased && args[0] == "rev-parse":
			return "", errStateRead
		}
		return real(ctx, dir, stdin, args...)
	}}

	_, err := plane.Sync(context.Background())
	if !errors.Is(err, ErrFlushRebaseFailed) || errors.Is(err, ErrFlushConflict) || !errors.Is(err, errInjectedGit) || !errors.Is(err, errStateRead) {
		t.Fatalf("err = %v, want ErrFlushRebaseFailed with the causes", err)
	}
}
