package integration

import (
	"context"
	"fmt"
	"strconv"
)

const (
	fetchBaseName = "origin/main"
	localBaseName = "main"
)

type MainSync interface {
	Sync(ctx context.Context, prs []int) error
	Unheld(rec DeliverableRecord, err error) error
	Base() string
}

type FetchSync struct {
	Repo Repo
}

func (s FetchSync) Sync(ctx context.Context, prs []int) error {
	if _, err := s.Repo.Git(ctx, s.Repo.Dir, "", "fetch", "-q", "origin", "+"+branchRef(mainBranch)+":"+refMain); err != nil {
		return fmt.Errorf("integration: fetch origin main: %w", err)
	}
	for _, n := range prs {
		if n <= 0 {
			continue
		}
		if err := fetchPRHead(ctx, s.Repo, n); err != nil {
			return err
		}
	}
	return nil
}

func (FetchSync) Unheld(_ DeliverableRecord, err error) error { return err }

func (FetchSync) Base() string { return fetchBaseName }

func fetchPRHead(ctx context.Context, repo Repo, pr int) error {
	num := strconv.Itoa(pr)
	if _, err := repo.Git(ctx, repo.Dir, "", "fetch", "-q", "origin", "+refs/pull/"+num+"/head:refs/evolve/pr/"+num); err != nil {
		return fmt.Errorf("integration: fetch the head of PR #%d: %w", pr, err)
	}
	return nil
}

type LocalSync struct {
	Repo Repo
}

func (s LocalSync) Sync(ctx context.Context, _ []int) error {
	head, err := LocalMain{Repo: s.Repo}.Head(ctx)
	if err != nil {
		return err
	}
	if _, err := s.Repo.Git(ctx, s.Repo.Dir, "", "update-ref", "--end-of-options", refMain, head); err != nil {
		return fmt.Errorf("integration: copy local main to %s: %w", refMain, err)
	}
	return nil
}

func (LocalSync) Unheld(rec DeliverableRecord, err error) error {
	return &Refusal{PR: rec.Ref(), Branch: rec.Branch, Reason: "has a head that the hub store does not hold, and the local landing fetches nothing: " + err.Error()}
}

func (LocalSync) Base() string { return localBaseName }

func (s LocalSync) contentOnRef(ctx context.Context, rec DeliverableRecord, ref string) (bool, error) {
	return s.Repo.contentOnRef(ctx, rec, ref)
}
