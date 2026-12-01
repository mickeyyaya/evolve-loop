package integration

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

var errSpyUnheld = errors.New("spy: the head is not held")

type spySync struct {
	syncs  [][]int
	unheld []int
	base   string
}

func (s *spySync) Sync(_ context.Context, prs []int) error {
	s.syncs = append(s.syncs, prs)
	return nil
}

func (s *spySync) Unheld(rec DeliverableRecord, _ error) error {
	s.unheld = append(s.unheld, rec.Ref())
	return errSpyUnheld
}

func (s *spySync) Base() string { return s.base }

func TestMainSyncNamesTheBaseOfEachSource(t *testing.T) {
	t.Parallel()
	adapters := []MainSync{FetchSync{}, LocalSync{}, &spySync{}}
	if len(adapters) != 3 {
		t.Fatal("every adapter must satisfy MainSync")
	}
	if got := (FetchSync{}).Base(); got != "origin/main" {
		t.Errorf("FetchSync.Base() = %q, want origin/main", got)
	}
	if got := (LocalSync{}).Base(); got != "main" {
		t.Errorf("LocalSync.Base() = %q, want main", got)
	}
}

func TestMainSyncUnheldKeepsTheErrorAtFetchAndRefusesAtLocal(t *testing.T) {
	t.Parallel()
	rec := DeliverableRecord{Source: SourceConsolePR, PR: 4}
	cause := errors.New("no such ref")

	if got := (FetchSync{}).Unheld(rec, cause); !errors.Is(got, cause) {
		t.Errorf("FetchSync.Unheld = %v, want the cause unchanged", got)
	}
	var refusal *Refusal
	got := (LocalSync{}).Unheld(rec, cause)
	if !errors.As(got, &refusal) || refusal.PR != 4 || !strings.Contains(refusal.Reason, "fetches nothing") || !strings.HasSuffix(refusal.Reason, "no such ref") {
		t.Errorf("LocalSync.Unheld = %v, want a Refusal of record 4 that names the cause", got)
	}
}

func TestFetchSyncSkipsReferencesThatAreNotPullRequests(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	sync := FetchSync{Repo: r.f.repo}

	if err := sync.Sync(context.Background(), []int{BranchRef("unit"), 0}); err != nil {
		t.Fatalf("FetchSync.Sync = %v, want no fetch of a pull ref for a branch reference", err)
	}
	if err := sync.Sync(context.Background(), []int{987}); err == nil {
		t.Error("FetchSync.Sync of a PR that origin lacks = nil, want the fetch failure")
	}
}

func TestTrainAsksThePortForTheMissingHeadAndTheBase(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	spy := &spySync{base: "SPY-BASE"}
	r.train.Sync = spy
	rec := r.pr(t, 5, "feat: five", map[string]string{"five.txt": "five\n"})
	r.f.g.Git("update-ref", "-d", "refs/evolve/pr/5")

	_, headErr := r.train.recHead(context.Background(), rec)

	if !errors.Is(headErr, errSpyUnheld) || len(spy.unheld) != 1 || spy.unheld[0] != 5 {
		t.Fatalf("recHead = %v, unheld = %v; want the answer of the port for record 5", headErr, spy.unheld)
	}
	r.f.g.Git("checkout", "-q", "-b", "pr-13", r.f.base)
	r.f.g.Git("commit", "-q", "--allow-empty", "-m", "nothing")
	r.f.g.Git("update-ref", "refs/evolve/pr/13", "pr-13")
	r.f.g.Git("checkout", "-q", "main")
	r.f.g.Git("update-ref", refMain, r.f.base)

	_, err := r.train.Record(context.Background(), 13, func(Evidence) (AuditBinding, error) { return AuditBinding{}, nil })

	var refusal *Refusal
	if !errors.As(err, &refusal) || !strings.Contains(refusal.Reason, "from SPY-BASE without it") {
		t.Errorf("Record = %v, want a Refusal whose advice names the base of the port", err)
	}
	if len(spy.syncs) == 0 {
		t.Error("the train never asked the port to sync")
	}
}

func TestTrainRecordAtLocalSourceAdvisesLocalMainForAPRKeyedRecord(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.f.g.Git("checkout", "-q", "-b", "pr-13", r.f.base)
	r.f.g.Git("commit", "-q", "--allow-empty", "-m", "nothing")
	r.f.g.Git("update-ref", "refs/evolve/pr/13", "pr-13")
	r.f.g.Git("checkout", "-q", "main")

	_, err := r.train.Record(context.Background(), 13, classBinder("docs-review"))

	var refusal *Refusal
	if !errors.As(err, &refusal) || !strings.HasSuffix(refusal.Reason, "from main without it.") {
		t.Errorf("Record = %v, want a Refusal whose advice names local main and not origin/main", err)
	}
}

func TestHostSpendRemovesTheRecordAtGitHubAndKeepsItAtLocal(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	rec := r.unit(t, 3, fileAlpha)
	path := rec.path(WaveDir(r.root, ConsoleWave))

	if err := (RecordHost{Root: r.root}).Spend(r.root, rec); err != nil {
		t.Fatalf("RecordHost.Spend = %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("RecordHost.Spend removed the record: %v", err)
	}
	if err := (GhHost{}).Spend(r.root, rec); err != nil {
		t.Fatalf("GhHost.Spend = %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("GhHost.Spend left the record: %v", err)
	}
}
