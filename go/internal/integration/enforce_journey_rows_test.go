package integration

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/overlap"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

type scriptedCI struct {
	verdict Verdict
	watched int
	onWatch func(n int)
}

func (c *scriptedCI) Open(_ context.Context, b Batch) (PR, error) {
	return PR{Number: 100 + c.watched, Tip: b.Tip}, nil
}

func (c *scriptedCI) Watch(context.Context, PR) (Verdict, error) {
	c.watched++
	if c.onWatch != nil {
		c.onWatch(c.watched)
	}
	return c.verdict, nil
}

func (c *scriptedCI) Rerun(context.Context, PR) error { return nil }

type recordingPorts struct {
	stubEnforcePorts
	briefDir string
	briefs   map[int]string
	requeued map[int]string
}

func (p *recordingPorts) Write(ctx context.Context, ej *Ejection) (string, error) {
	path, err := FileBriefStore{Dir: p.briefDir}.Write(ctx, ej)
	if err != nil {
		return path, err
	}
	if p.briefs == nil {
		p.briefs = map[int]string{}
	}
	p.briefs[ej.Cycle] = path
	return path, nil
}

func (p *recordingPorts) Requeue(_ context.Context, rec DeliverableRecord, briefPath string) error {
	if p.requeued == nil {
		p.requeued = map[int]string{}
	}
	p.requeued[rec.Cycle] = briefPath
	return nil
}

type journeyWorld struct {
	origin *gittest.Repo
	plane  *gittest.Repo
	repo   Repo
	base   string
	ci     *scriptedCI
	ports  *recordingPorts
}

func newJourneyWorld(t *testing.T, verdict Verdict) *journeyWorld {
	t.Helper()
	seed := gittest.Fixture(t)
	for _, f := range []string{"a.txt", "b.txt", "c.txt"} {
		seed.Write(f, "base\n")
	}
	seed.Git("add", "-A")
	seed.Git("commit", "-q", "-m", "seed")
	origin := gittest.Bare(t)
	seed.Git("push", "-q", origin.Dir, "main")
	plane := gittest.Clone(t, origin.Dir)
	w := &journeyWorld{
		origin: origin, plane: plane, repo: Repo{Dir: plane.Dir, Git: SysGit()},
		base: seed.Git("rev-parse", "HEAD"),
		ci:   &scriptedCI{verdict: verdict},
	}
	w.ports = &recordingPorts{briefDir: t.TempDir()}
	return w
}

func (w *journeyWorld) deliver(t *testing.T, cycle int, file, body string) DeliverableRecord {
	t.Helper()
	clone := gittest.Clone(t, w.origin.Dir)
	clone.Write(file, body)
	clone.Git("add", "-A")
	clone.Git("commit", "-q", "-m", "lane "+strconv.Itoa(cycle))
	sha := clone.Git("rev-parse", "HEAD")
	w.plane.Git("fetch", "-q", clone.Dir, sha)
	patch, err := w.repo.PatchID(context.Background(), sha)
	if err != nil {
		t.Fatal(err)
	}
	return DeliverableRecord{
		Wave: "1", Cycle: cycle, Trailer: CycleTrailer(cycle),
		Commits:     []CommitIdentity{{SHA: sha, BaseSHA: w.base, PatchID: patch}},
		Audit:       AuditBinding{TreeSHA: strings.Repeat("1", 40), ArtifactSHA: strings.Repeat("a", 64)},
		Scope:       []string{file},
		Risk:        "low",
		DeliveredAt: time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC),
	}
}

func (w *journeyWorld) consoleCommit(t *testing.T, file, body string) {
	t.Helper()
	other := gittest.Clone(t, w.origin.Dir)
	other.Write(file, body)
	other.Git("add", "-A")
	other.Git("commit", "-q", "-m", "console commit")
	other.Git("push", "-q", "origin", "main")
}

func (w *journeyWorld) actor() EnforceActor {
	return EnforceActor{
		Repo: w.repo,
		Merger: Merger{
			CI:   w.ci,
			Main: GitMain{Repo: w.repo},
		},
		Batcher: LaneBatcher{Repo: w.repo, Wave: "1", Composer: Composer{
			Repo: w.repo,
			Gate: func(context.Context, string, overlap.Tier) error { return nil },
		}},
		Plane:   PlaneOf(w.repo, mainsource.Main{}),
		Requeue: w.ports,
		Briefs:  w.ports,
		Promote: w.ports,
	}
}

func (w *journeyWorld) batch(recs ...DeliverableRecord) PendingBatch {
	return PendingBatch{Pool: 1, Index: 1, Base: w.base, Members: recs}
}

func (w *journeyWorld) originMain() string { return w.origin.Git("rev-parse", "main") }

func TestEnforceJourney_Section11(t *testing.T) {
	t.Run("a fully wired actor reports no missing port", func(t *testing.T) {
		w := newJourneyWorld(t, Green)
		if missing := w.actor().Missing(); len(missing) != 0 {
			t.Fatalf("Missing() = %v, want empty", missing)
		}
	})

	t.Run("row 3: a red batch lands nothing", func(t *testing.T) {
		w := newJourneyWorld(t, Red)
		recA := w.deliver(t, 11, "a.txt", "lane A\n")
		before := w.originMain()

		res, err := w.actor().Flush(context.Background(), w.batch(recA))
		if err != nil {
			t.Fatalf("Flush: %v", err)
		}
		if w.originMain() != before {
			t.Fatalf("origin main moved from %s to %s on a red batch", before, w.originMain())
		}
		if res.Members[11].Status != MemberEjected || res.Members[11].Landed {
			t.Fatalf("member = %+v, want ejected and not landed", res.Members[11])
		}
	})

	t.Run("row 5: main moves while the batch is tested and the batch lands after a recompose", func(t *testing.T) {
		w := newJourneyWorld(t, Green)
		recA := w.deliver(t, 11, "a.txt", "lane A\n")
		w.ci.onWatch = func(n int) {
			if n == 1 {
				w.consoleCommit(t, "c.txt", "console\n")
			}
		}

		res, err := w.actor().Flush(context.Background(), w.batch(recA))
		if err != nil {
			t.Fatalf("Flush: %v", err)
		}
		if res.Members[11].Status != MemberMerged || w.ci.watched != 2 {
			t.Fatalf("member = %+v after %d CI runs, want merged after 2", res.Members[11], w.ci.watched)
		}
		if a, c := w.origin.Git("show", "main:a.txt"), w.origin.Git("show", "main:c.txt"); a != "lane A" || c != "console" {
			t.Fatalf("origin a.txt %q c.txt %q, want the lane and the console commit", a, c)
		}
	})

	t.Run("row 5b: main moves past MaxMoves and the driver keeps the member pending and records the failure", func(t *testing.T) {
		w := newJourneyWorld(t, Green)
		recA := w.deliver(t, 11, "a.txt", "lane A\n")
		w.ci.onWatch = func(n int) { w.consoleCommit(t, "c.txt", "console "+strconv.Itoa(n)+"\n") }
		listed := ListedRecord{Path: filepath.Join("root", "integration-1", "deliverable-11.json"), Pool: 1, Record: recA}
		r := newDriverRig(1, listed)
		r.stage = policy.FleetIntegrationEnforce
		r.d.ShadowBase = w.base
		r.d.Actors[policy.FleetIntegrationEnforce] = w.actor()

		err := r.d.EndWave(context.Background())

		if !errors.Is(err, ErrMainMoved) {
			t.Fatalf("EndWave error = %v, want ErrMainMoved", err)
		}
		rec := r.store.get(1)
		if w.ci.watched != MaxMoves+1 || rec.Members[11].Status != MemberPending || rec.Ended {
			t.Fatalf("CI runs %d, record %+v, want %d runs, a pending member and no Ended", w.ci.watched, rec, MaxMoves+1)
		}
		if len(rec.Failures) != 1 || rec.Failures[0].Step != "flush" {
			t.Fatalf("failures = %+v, want one flush failure", rec.Failures)
		}
		if got := w.origin.Git("show", "main:a.txt"); got != "base" {
			t.Fatalf("a.txt on origin = %q, the member must not land", got)
		}
	})
}

func TestEnforceJourney_Row9_TheDriverAloneWritesEndedAtEnforce(t *testing.T) {
	r := newDriverRig(5)
	r.stage = policy.FleetIntegrationEnforce
	ports := &stubEnforcePorts{}
	actor := EnforceActor{
		Merger:  Merger{CI: &scriptedCI{verdict: Green}, Main: idleMain{}},
		Batcher: LaneBatcher{Composer: Composer{Gate: func(context.Context, string, overlap.Tier) error { return nil }}},
		Plane:   ports, Requeue: ports, Briefs: ports, Promote: ports,
	}
	r.d.Actors[policy.FleetIntegrationEnforce] = actor

	own, err := actor.WaveEnd(context.Background(), WaveRecord{Pool: 5, Epoch: 7, ShadowBase: shaBase})
	if err != nil || own.Ended || own.LastCycle != 0 {
		t.Fatalf("actor WaveEnd = %+v, %v, want neither Ended nor LastCycle", own, err)
	}
	if err := r.d.EndWave(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rec := r.store.get(5); !rec.Ended || rec.LastCycle != 99 {
		t.Fatalf("record = ended %v last %d, want the driver to write Ended and LastCycle", rec.Ended, rec.LastCycle)
	}
}

type idleMain struct{}

func (idleMain) Head(context.Context) (string, error)      { return shaBase, nil }
func (idleMain) FastForward(context.Context, string) error { return nil }

func TestEnforceJourney_Row10g_AConsolePRRecordedTwiceKeepsTheSecondRecord(t *testing.T) {
	dir := t.TempDir()
	first := onceRecord(0, "p1", "sha-first")
	first.Source, first.PR, first.Wave = SourceConsolePR, 42, ConsoleWave
	first.Audit = AuditBinding{TreeSHA: strings.Repeat("1", 40), ArtifactSHA: strings.Repeat("a", 64)}
	second := first
	second.Commits = []CommitIdentity{{SHA: "sha-second", BaseSHA: "b0", PatchID: "p2"}}

	for _, rec := range []DeliverableRecord{first, second} {
		if _, err := WriteRecord(dir, rec); err != nil {
			t.Fatalf("WriteRecord: %v", err)
		}
	}

	got, err := ReadRecord(PRRecordPath(dir, 42))
	if err != nil || !slices.Equal(patchIDsOf(got), []string{"p2"}) {
		t.Fatalf("record = %+v, %v, want the second record", got, err)
	}
}
