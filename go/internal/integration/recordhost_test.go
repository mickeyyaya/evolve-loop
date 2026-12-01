package integration

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
)

type headStub struct {
	sha string
	err error
}

func (h headStub) Head(context.Context) (string, error) { return h.sha, h.err }

func recordHostFixture(t *testing.T, main headReader) (RecordHost, DeliverableRecord, DeliverableRecord) {
	t.Helper()
	f := newComposeFixture(t)
	host := RecordHost{Root: t.TempDir(), Main: main}
	prRec := f.console(t, 4, "feat: four", map[string]string{"four.txt": "4\n"})
	branchRec := f.console(t, 5, "feat: five", map[string]string{"five.txt": "5\n"})
	branchRec.Source, branchRec.PR, branchRec.Branch = SourceConsoleBranch, 0, "cl/five"
	for _, rec := range []DeliverableRecord{prRec, branchRec} {
		if _, err := WriteRecord(WaveDir(host.Root, ConsoleWave), rec); err != nil {
			t.Fatal(err)
		}
	}
	return host, prRec, branchRec
}

func TestRecordHostCloseMarksLandedLocal(t *testing.T) {
	t.Parallel()
	host, prRec, _ := recordHostFixture(t, headStub{sha: sha('a')})

	if err := host.Close(context.Background(), 4, "ignored body"); err != nil {
		t.Fatalf("Close: %v", err)
	}

	got, ok := FindPRRecord(host.Root, 4)
	if !ok || got.Landed == nil || got.Landed.Main != sha('a') {
		t.Fatalf("record after Close = %+v, %v; want landed_local with the main SHA %s", got, ok, sha('a'))
	}
	if len(got.Commits) != len(prRec.Commits) || got.Commits[0].SHA != prRec.Commits[0].SHA || got.PR != 4 {
		t.Errorf("Close changed more than the landing mark: %+v", got)
	}
	raw, err := os.ReadFile(PRRecordPath(WaveDir(host.Root, ConsoleWave), 4))
	if err != nil || !strings.Contains(string(raw), `"landed_local"`) || !strings.Contains(string(raw), sha('a')) {
		t.Errorf("the record file lacks the landed_local mark: %s, %v", raw, err)
	}
}

func TestRecordHostCloseMarksABranchRecordAndFailsLoudlyOnAnUnknownReference(t *testing.T) {
	t.Parallel()
	host, _, branchRec := recordHostFixture(t, headStub{sha: sha('b')})

	if err := host.Close(context.Background(), branchRec.Ref(), ""); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got, ok := FindConsoleRecord(host.Root, branchRec.Ref()); !ok || !got.LandedLocal() || got.Branch != "cl/five" {
		t.Errorf("branch record after Close = %+v, %v", got, ok)
	}
	if err := host.Close(context.Background(), 99, ""); !errors.Is(err, errNoRecord) {
		t.Errorf("Close of an unknown reference = %v, want the loud refusal", err)
	}
}

func TestRecordHostCloseFailsWhenMainCannotBeRead(t *testing.T) {
	t.Parallel()
	boom := errors.New("no main")
	host, _, _ := recordHostFixture(t, headStub{err: boom})

	if err := host.Close(context.Background(), 4, ""); !errors.Is(err, boom) {
		t.Fatalf("Close = %v, want the read failure", err)
	}
	if got, _ := FindPRRecord(host.Root, 4); got.LandedLocal() {
		t.Error("a failed Close marked the record")
	}
}

func TestRecordHostReadyListsOnlyTheRecordsThatHaveNotLanded(t *testing.T) {
	t.Parallel()
	host, _, branchRec := recordHostFixture(t, headStub{sha: sha('a')})
	if err := host.Close(context.Background(), 4, ""); err != nil {
		t.Fatal(err)
	}

	ready, err := host.Ready(context.Background())

	if want := []int{branchRec.Ref()}; err != nil || !slices.Equal(ready, want) {
		t.Fatalf("Ready = %v, %v; want %v", ready, err, want)
	}
}

func TestRecordHostStateReadsTheRecord(t *testing.T) {
	t.Parallel()
	host, _, _ := recordHostFixture(t, headStub{sha: sha('a')})
	open, err := host.State(context.Background(), 4)
	if err != nil || open != stateOpen {
		t.Fatalf("State of a waiting record = %q, %v; want OPEN", open, err)
	}
	if err := host.Close(context.Background(), 4, ""); err != nil {
		t.Fatal(err)
	}

	landed, err := host.State(context.Background(), 4)

	if err != nil || landed != stateLandedLocal {
		t.Fatalf("State of a landed record = %q, %v; want LANDED_LOCAL", landed, err)
	}
	if _, err := host.State(context.Background(), 98); err == nil {
		t.Error("State of an unknown reference must fail")
	}
}

func TestRecordHostCommentWritesTheBriefBesideTheRecord(t *testing.T) {
	t.Parallel()
	host, _, branchRec := recordHostFixture(t, headStub{sha: sha('a')})

	if err := host.Comment(context.Background(), 4, "ejected PR #4 on a conflict"); err != nil {
		t.Fatalf("Comment: %v", err)
	}
	if err := host.Comment(context.Background(), branchRec.Ref(), "ejected branch cl/five"); err != nil {
		t.Fatalf("Comment: %v", err)
	}

	brief, err := os.ReadFile(strings.TrimSuffix(PRRecordPath(WaveDir(host.Root, ConsoleWave), 4), ".json") + briefSuffix)
	if err != nil || string(brief) != "ejected PR #4 on a conflict" {
		t.Errorf("brief of PR 4 = %q, %v", brief, err)
	}
	branchBrief, err := os.ReadFile(strings.TrimSuffix(BranchRecordPath(WaveDir(host.Root, ConsoleWave), "cl/five"), ".json") + briefSuffix)
	if err != nil || !strings.Contains(string(branchBrief), "cl/five") {
		t.Errorf("brief of the branch = %q, %v", branchBrief, err)
	}
	if set := ListRecords(host.Root); len(set.Failures) != 0 || len(set.Listed) != 2 {
		t.Errorf("a brief file disturbed the record listing: %+v", set)
	}
	if err := host.Comment(context.Background(), 97, "x"); !errors.Is(err, errNoRecord) {
		t.Error("Comment on an unknown reference must fail")
	}
}

func TestRecordHostCommentFailsWhenTheBriefCannotBeWritten(t *testing.T) {
	t.Parallel()
	host, _, _ := recordHostFixture(t, headStub{sha: sha('a')})
	briefPath := strings.TrimSuffix(PRRecordPath(WaveDir(host.Root, ConsoleWave), 4), ".json") + briefSuffix
	if err := os.MkdirAll(briefPath, 0o755); err != nil {
		t.Fatal(err)
	}

	err := host.Comment(context.Background(), 4, "x")

	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) {
		t.Fatalf("Comment = %v, want the write failure of the brief path", err)
	}
}

func TestRecordHostHasNoBatchPRsAndNoHeadOID(t *testing.T) {
	t.Parallel()
	host := RecordHost{}

	batches, batchErr := host.OpenBatches(context.Background())
	oid, oidErr := host.HeadOID(context.Background(), 1)

	if len(batches) != 0 || batchErr != nil || oid != "" || oidErr != nil {
		t.Fatalf("OpenBatches = %v, %v; HeadOID = %q, %v; want none", batches, batchErr, oid, oidErr)
	}
}
