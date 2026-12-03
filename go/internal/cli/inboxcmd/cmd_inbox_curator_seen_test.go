package inboxcmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/inboxcurator"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

type seenRun struct {
	run    *curatorRun
	root   string
	stderr *bytes.Buffer
	emits  *int
}

func newSeenRun(t *testing.T, req curateRequest) seenRun {
	t.Helper()
	root := plainCuratorRoot(t, `{}`)
	req.root = root
	center := signalcenter.New()
	emits := 0
	center.Subscribe(func(signalcenter.Event) { emits++ })
	stderr := &bytes.Buffer{}
	return seenRun{run: &curatorRun{req: req, stderr: stderr, signals: center}, root: root, stderr: stderr, emits: &emits}
}

func judgmentMerge(evidence string) inboxcurator.Proposal {
	return inboxcurator.Proposal{Kind: inboxcurator.ProposeMerge, ID: "b", Target: "a", Reason: "overlap", Evidence: []string{evidence}}
}

func TestCuratorRun_ARepeatJudgmentProposalIsReportedButNotEmittedAgain(t *testing.T) {
	t.Parallel()
	s := newSeenRun(t, curateRequest{apply: true})
	det := inboxcurator.Proposal{Kind: inboxcurator.ProposeConsume, ID: "c", Deterministic: true}

	first := s.run.settle([]inboxcurator.Proposal{judgmentMerge("similarity 0.60"), det}, nil)
	afterFirst := *s.emits
	second := s.run.settle([]inboxcurator.Proposal{judgmentMerge("similarity 0.60"), det}, nil)
	afterSecond := *s.emits
	s.run.settle([]inboxcurator.Proposal{judgmentMerge("similarity 0.75")}, nil)

	if afterFirst != 2 || afterSecond != 3 || *s.emits != 4 {
		t.Errorf("emits = %d, %d, %d, want 2 then 3 (only the deterministic repeats) then 4 (changed evidence)", afterFirst, afterSecond, *s.emits)
	}
	if len(first.Proposals) != 2 || len(second.Proposals) != 2 {
		t.Errorf("reports = %d and %d proposals, want both complete", len(first.Proposals), len(second.Proposals))
	}
}

func TestCuratorRun_APlainRunEmitsNothingAndRemembersNothing(t *testing.T) {
	t.Parallel()
	s := newSeenRun(t, curateRequest{})

	report := s.run.settle([]inboxcurator.Proposal{judgmentMerge("e")}, nil)

	if _, err := os.Stat(filepath.Join(s.root, ".evolve", curatorSeenFile)); !os.IsNotExist(err) || *s.emits != 0 || len(report.Proposals) != 1 {
		t.Errorf("seen file err = %v, emits = %d, want no file and no emit", err, *s.emits)
	}
}

func TestCuratorRun_ARunWithNothingNewLeavesTheSeenFileAlone(t *testing.T) {
	t.Parallel()
	s := newSeenRun(t, curateRequest{event: true})
	s.run.settle([]inboxcurator.Proposal{judgmentMerge("e")}, nil)
	path := filepath.Join(s.root, ".evolve", curatorSeenFile)
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, before.ModTime().Add(-3600e9), before.ModTime().Add(-3600e9)); err != nil {
		t.Fatal(err)
	}
	stale, _ := os.Stat(path)

	s.run.settle([]inboxcurator.Proposal{judgmentMerge("e")}, nil)

	after, _ := os.Stat(path)
	if !after.ModTime().Equal(stale.ModTime()) {
		t.Errorf("the seen file was rewritten with nothing new")
	}
}

func TestCuratorRun_ABadSeenFileIsWarnedAndTreatedAsEmpty(t *testing.T) {
	t.Parallel()
	s := newSeenRun(t, curateRequest{apply: true})
	if err := os.WriteFile(filepath.Join(s.root, ".evolve", curatorSeenFile), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	s.run.settle([]inboxcurator.Proposal{judgmentMerge("e")}, nil)

	if *s.emits != 1 || !strings.Contains(s.stderr.String(), "WARN the seen file "+curatorSeenFile) {
		t.Errorf("emits = %d stderr = %q, want the proposal emitted and the bad file warned", *s.emits, s.stderr.String())
	}
}

func TestCuratorRun_ASeenFileThatCannotBeReadOrWrittenIsWarned(t *testing.T) {
	t.Parallel()
	s := newSeenRun(t, curateRequest{apply: true})
	if err := os.MkdirAll(filepath.Join(s.root, ".evolve", curatorSeenFile), 0o755); err != nil {
		t.Fatal(err)
	}

	s.run.settle([]inboxcurator.Proposal{judgmentMerge("e")}, nil)

	out := s.stderr.String()
	if *s.emits != 1 || !strings.Contains(out, "read the seen file") || !strings.Contains(out, "write the seen file") {
		t.Errorf("emits = %d stderr = %q, want a read warning and a write warning", *s.emits, out)
	}
}
