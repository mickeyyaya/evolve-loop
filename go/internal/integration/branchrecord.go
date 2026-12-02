package integration

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	SourceConsoleBranch  = "console-branch"
	branchRecordPrefix   = recordPrefix + "branch-"
	sourceBranchKey      = "Source-Branch: "
	branchRefBits        = 2
	branchSlugDigestSize = 4
)

var unsafeSlug = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

type LocalLanding struct {
	Main string `json:"main"`
}

func BranchRef(branch string) int {
	sum := sha256.Sum256([]byte(branch))
	return -1 - int(binary.BigEndian.Uint32(sum[:4])>>branchRefBits)
}

func BranchRecordPath(dir, branch string) string {
	sum := sha256.Sum256([]byte(branch))
	slug := strings.Trim(unsafeSlug.ReplaceAllString(branch, "-"), "-")
	return filepath.Join(dir, branchRecordPrefix+slug+"-"+hex.EncodeToString(sum[:branchSlugDigestSize])+".json")
}

func (r DeliverableRecord) branchMissing() []string {
	var m []string
	if strings.TrimSpace(r.Branch) == "" {
		m = append(m, "branch")
	}
	if r.PR != 0 {
		m = append(m, "no pr (a branch record has none)")
	}
	if r.Cycle != 0 {
		m = append(m, "no cycle (a console record has none)")
	}
	return m
}

func sourceBranchLine(branch string) string { return sourceBranchKey + branch }

func HasSourceBranch(message, branch string) bool {
	if branch == "" {
		return false
	}
	want := sourceBranchLine(branch)
	for _, l := range strings.Split(message, "\n") {
		if strings.TrimSpace(l) == want {
			return true
		}
	}
	return false
}

func (r DeliverableRecord) HeadRef() string {
	if r.Source == SourceConsoleBranch {
		return branchRef(r.Branch)
	}
	return prHeadRef(r.PR)
}

func (r DeliverableRecord) LandedLocal() bool { return r.Landed != nil }

func (r DeliverableRecord) EndsAt(sha string) bool {
	return len(r.Commits) > 0 && r.Commits[len(r.Commits)-1].SHA == sha
}

func FindConsoleRecord(root string, ref int) (DeliverableRecord, bool) {
	if ref > 0 {
		return FindPRRecord(root, ref)
	}
	for _, l := range ListRecords(root).Listed {
		if l.Record.Source == SourceConsoleBranch && l.Record.Ref() == ref {
			return l.Record, true
		}
	}
	return DeliverableRecord{}, false
}

func (t Train) RecordBranch(ctx context.Context, branch string, bind Binder) (string, error) {
	if err := t.Sync.Sync(ctx, nil); err != nil {
		return "", err
	}
	refuse := &Refusal{PR: BranchRef(branch), Branch: branch}
	commits, err := t.commitsOf(ctx, branchRef(branch), refuse)
	if err != nil {
		return "", err
	}
	ev, err := t.evidence(ctx, commits)
	if err != nil {
		return "", err
	}
	if ev.DiffSHA == Digest(nil) {
		return "", refuse.with(noBindingPrefix + "its commits have no net change. Next: delete the branch.")
	}
	binding, err := bind(ev)
	if err != nil {
		return "", refuse.with(noBindingPrefix + err.Error())
	}
	rec := DeliverableRecord{Source: SourceConsoleBranch, Wave: ConsoleWave, Branch: branch, Commits: commits, Audit: binding}
	return WriteRecord(WaveDir(t.Root, ConsoleWave), rec)
}

func (r Refusal) with(reason string) *Refusal {
	r.Reason = reason
	return &r
}

func (r Refusal) label() string {
	if r.Branch != "" {
		return "branch " + r.Branch
	}
	return fmt.Sprintf("PR #%d", r.PR)
}

func (r Refusal) mergeReason(sha string, parents []string) string {
	if r.Branch == "" {
		return mergeReason(sha, parents)
	}
	short := make([]string, len(parents))
	for i, p := range parents {
		short[i] = ShortSHA(p)
	}
	return "commit " + ShortSHA(sha) + " is a merge of " + strings.Join(short, " and ") + ", and the train composes a linear branch. Next: put the commits on a new branch from main without the merge, then run record --branch on it."
}
