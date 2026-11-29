package integration

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/overlap"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

type movingCI struct {
	world  *headsWorld
	moves  atomic.Int32
	moving bool
}

func (c *movingCI) Open(_ context.Context, b Batch) (PR, error) {
	return PR{Number: 101, Tip: b.Tip}, nil
}

func (c *movingCI) Watch(context.Context, PR) (Verdict, error) {
	if c.moving {
		n := c.moves.Add(1)
		other := gittest.Clone(c.world.t, c.world.origin.Dir)
		other.Write("c.txt", "console "+strconv.Itoa(int(n))+"\n")
		other.Git("add", "-A")
		other.Git("commit", "-q", "-m", "console commit")
		other.Git("push", "-q", "origin", "main")
	}
	return Green, nil
}

func (c *movingCI) Rerun(context.Context, PR) error { return nil }

type countingMain struct {
	GitMain
	forwards atomic.Int32
}

func (m *countingMain) FastForward(ctx context.Context, tip string) error {
	m.forwards.Add(1)
	return m.GitMain.FastForward(ctx, tip)
}

func (w *headsWorld) actor(ci CI, main Main, ports *stubEnforcePorts) EnforceActor {
	return EnforceActor{
		Repo:   w.repo,
		Merger: Merger{CI: ci, Main: main, Heads: LaneHeads{Repo: w.repo}.Heads},
		Batcher: LaneBatcher{Repo: w.repo, Wave: "1", Composer: Composer{
			Repo: w.repo,
			Gate: func(context.Context, string, overlap.Tier) error { return nil },
		}},
		Plane:   PlaneOf(w.repo),
		Requeue: ports,
		Briefs:  ports,
		Promote: ports,
	}
}

func (w *headsWorld) pending(recs ...DeliverableRecord) PendingBatch {
	return PendingBatch{Pool: 1, Index: 1, Base: w.base, Members: recs}
}

func TestEnforceJourney_Row10c_ALanePatchMismatchEjectsTheMemberAndTheOtherLands(t *testing.T) {
	w := newHeadsWorld(t)
	tampered := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	clean := w.deliver(t, 12, "lane/12", laneEdit{"b.txt", "lane B\n", "lane 12"})
	w.moveLane(t, "lane/11", laneEdit{"a.txt", "rewritten after delivery\n", "lane 11"})
	ports := &stubEnforcePorts{briefPath: filepath.Join(t.TempDir(), "brief-11.txt")}

	res, err := w.actor(stubCI{verdict: Green}, GitMain{Repo: w.repo}, ports).Flush(context.Background(), w.pending(tampered, clean))

	if err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if res.Members[11].Status != MemberEjected || res.Members[11].Landed || res.Members[12].Status != MemberMerged {
		t.Fatalf("members = %+v, want 11 ejected and 12 merged", res.Members)
	}
	if !slices.Equal(ports.requeued, []int{11}) || !slices.Equal(ports.promoted, []int{12}) {
		t.Fatalf("requeued %v promoted %v, want [11] and [12]", ports.requeued, ports.promoted)
	}
	if got := w.origin.Git("show", "main:a.txt"); got != "base" {
		t.Fatalf("a.txt on origin = %q: the tampered member must not land", got)
	}
	if got := w.origin.Git("show", "main:b.txt"); got != "lane B" {
		t.Fatalf("b.txt on origin = %q: the clean member must land", got)
	}
}

func TestEnforceJourney_Row10f_AGoneLaneRefComposesFromTheRecordAndEjectsNothing(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	w.dropLane("lane/11")
	ports := &stubEnforcePorts{briefPath: filepath.Join(t.TempDir(), "brief-11.txt")}

	res, err := w.actor(stubCI{verdict: Green}, GitMain{Repo: w.repo}, ports).Flush(context.Background(), w.pending(rec))

	if err != nil || res.Members[11].Status != MemberMerged || !res.Members[11].Landed {
		t.Fatalf("Flush = %+v, %v; want cycle 11 merged", res.Members, err)
	}
	if len(ports.requeued) != 0 {
		t.Fatalf("requeued %v, want nothing ejected", ports.requeued)
	}
	if got := w.origin.Git("show", "main:a.txt"); got != "lane A" {
		t.Fatalf("a.txt on origin = %q, want the lane content", got)
	}
}

func TestEnforceJourney_Row10d_ASamePatchRetryWithANewShaLandsAndEjectsNothing(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	w.moveLane(t, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11 retried"})
	ports := &stubEnforcePorts{briefPath: filepath.Join(t.TempDir(), "brief-11.txt")}

	res, err := w.actor(stubCI{verdict: Green}, GitMain{Repo: w.repo}, ports).Flush(context.Background(), w.pending(rec))

	if err != nil || res.Members[11].Status != MemberMerged || len(ports.requeued) != 0 {
		t.Fatalf("Flush = %+v, %v, requeued %v; want merged and nothing ejected", res.Members, err, ports.requeued)
	}
	if got := w.origin.Git("show", "main:a.txt"); got != "lane A" {
		t.Fatalf("a.txt on origin = %q, want the lane content", got)
	}
}

func (w *headsWorld) driver(pool int, holder uint64, store *memStore, actor EnforceActor, listed ...ListedRecord) *Driver {
	return &Driver{
		Pool: pool, Holder: holder, ShadowBase: w.base,
		Stage:   func() (string, error) { return policy.FleetIntegrationEnforce, nil },
		Actors:  map[string]Actor{policy.FleetIntegrationEnforce: actor},
		Epoch:   &fixedEpoch{n: holder},
		Store:   store,
		Records: func() RecordSet { return RecordSet{Listed: listed} },
		Flush:   FlushPolicy{Cap: 10, MaxAgeMinutes: 600},
		Clean:   func() Readiness { return Readiness{Clean: []int{1, 2}} },
		Last:    func(context.Context) (int, error) { return 99, nil },
		Now:     func() time.Time { return driverNow },
		Publish: &sink{},
	}
}

func listedIn(pool int, rec DeliverableRecord) ListedRecord {
	return ListedRecord{Path: filepath.Join("root", "integration-"+strconv.Itoa(pool), "deliverable-"+strconv.Itoa(rec.Cycle)+".json"), Pool: pool, Record: rec}
}

func TestEnforceJourney_Row8_TheFirstEnforcePoolKeepsItsOpenBatchForTheNextWave(t *testing.T) {
	runRow8(t, 1, 1)
}

func TestEnforceJourney_Row8_ALaterPoolHandsItsOpenBatchToTheNextPool(t *testing.T) {
	runRow8(t, 2, 3)
}

func runRow8(t *testing.T, firstPool, nextPool int) {
	t.Helper()
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	store := newMemStore()
	if firstPool == 2 {
		store.records[1] = WaveRecord{Pool: 1, Epoch: 7, Ended: true, ShadowBase: w.base, Members: map[int]MemberState{}, Stage: policy.FleetIntegrationEnforce}
	}
	ci := &movingCI{world: w, moving: true}
	main := &countingMain{GitMain: GitMain{Repo: w.repo}}
	ports := &stubEnforcePorts{briefPath: filepath.Join(t.TempDir(), "brief-11.txt")}

	err := w.driver(firstPool, 7, store, w.actor(ci, main, ports), listedIn(firstPool, rec)).EndWave(context.Background())

	if err == nil {
		t.Fatal("EndWave of the first pool succeeded although main moved past the retry bound")
	}
	first := store.get(firstPool)
	if first.Ended || first.Members[11].Status != MemberPending || main.forwards.Load() != 0 {
		t.Fatalf("first pool = %+v after %d fast-forwards, want the member pending, no Ended and no landing", first, main.forwards.Load())
	}
	if got := w.origin.Git("show", "main:a.txt"); got != "base" {
		t.Fatalf("a.txt on origin = %q before the next wave, want base", got)
	}

	ci.moving = false
	err = w.driver(nextPool, 8, store, w.actor(ci, main, ports), listedIn(firstPool, rec)).EndWave(context.Background())

	if err != nil {
		t.Fatalf("EndWave of the next wave: %v", err)
	}
	next := store.get(nextPool)
	if next.Members[11].Status != MemberMerged || !next.Members[11].Landed || !next.Ended {
		t.Fatalf("next pool = %+v, want the open member merged and the wave ended", next)
	}
	if main.forwards.Load() != 1 || !slices.Equal(ports.promoted, []int{11}) || len(ports.requeued) != 0 {
		t.Fatalf("fast-forwards %d promoted %v requeued %v, want one landing, one promotion and no requeue", main.forwards.Load(), ports.promoted, ports.requeued)
	}
	if got := w.origin.Git("show", "main:a.txt"); got != "lane A" {
		t.Fatalf("a.txt on origin = %q, want the lane content once", got)
	}
	if nextPool != firstPool && !reflect.DeepEqual(store.get(firstPool), first) {
		t.Fatalf("the first pool record changed while the next pool ran: %+v", store.get(firstPool))
	}
}

func TestEnforceJourney_Row8_ASettledOlderPoolIsNotAdoptedByTheNextWave(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	store := newMemStore()
	store.records[1] = WaveRecord{Pool: 1, Epoch: 7, Ended: true, ShadowBase: w.base, Members: map[int]MemberState{
		11: {Status: MemberMerged, Landed: true, PatchIDs: patchIDsOf(rec)},
	}}
	main := &countingMain{GitMain: GitMain{Repo: w.repo}}
	ports := &stubEnforcePorts{briefPath: filepath.Join(t.TempDir(), "brief-11.txt")}

	err := w.driver(2, 8, store, w.actor(&movingCI{world: w}, main, ports), listedIn(1, rec)).Tick(context.Background())

	if err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if got := store.get(2).Members; len(got) != 0 || main.forwards.Load() != 0 {
		t.Fatalf("pool 2 members %+v after %d fast-forwards, want none adopted and nothing landed", got, main.forwards.Load())
	}
}

func TestEnforceJourney_Row10d_ARebasedSamePatchRetryOnANewerMainLandsAndEjectsNothing(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	w.advanceMain(t, "c.txt", "console\n")
	w.moveLane(t, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11 rebuilt on the newer main"})
	ports := &stubEnforcePorts{briefPath: filepath.Join(t.TempDir(), "brief-11.txt")}

	res, err := w.actor(stubCI{verdict: Green}, GitMain{Repo: w.repo}, ports).Flush(context.Background(), w.pending(rec))

	if err != nil || res.Members[11].Status != MemberMerged || len(ports.requeued) != 0 {
		t.Fatalf("Flush = %+v, %v, requeued %v; want merged and nothing ejected", res.Members, err, ports.requeued)
	}
}
