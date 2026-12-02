package looppreflight

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const reconcileCommand = "evolve sync-main"

const baseDivergenceTimeout = 60 * time.Second

type baseState struct {
	Skipped bool
	Reason  string
	Branch  string
	Ahead   int
	Behind  int
	Against string
}

var baseDivergenceProbe = defaultBaseDivergenceProbe

var newGit = gitexec.Default

func defaultBaseDivergenceProbe(ctx context.Context, projectRoot string) (baseState, error) {
	g := newGit(projectRoot)

	if _, err := g.Output(ctx, "rev-parse", "--is-inside-work-tree"); err != nil {
		return baseState{Skipped: true, Reason: "not a git work tree"}, nil
	}
	branch, err := g.Output(ctx, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return baseState{}, fmt.Errorf("resolve current branch: %w", err)
	}
	if branch == "" || branch == "HEAD" {
		return baseState{Skipped: true, Reason: "detached HEAD — no base branch to compare"}, nil
	}
	main, err := mainsource.Resolve(ctx, projectRoot)
	if err != nil {
		return baseState{}, err
	}
	if main.Source == policy.MainSourceLocal {
		return localBaseState(ctx, g, branch, main)
	}
	remotes, err := g.Output(ctx, "remote")
	if err != nil {
		return baseState{}, fmt.Errorf("list remotes: %w", err)
	}
	if !hasRemoteOrigin(remotes) {
		return baseState{Skipped: true, Reason: "no `origin` remote"}, nil
	}

	if err := g.Run(ctx, "fetch", "origin", branch); err != nil {
		return baseState{}, fmt.Errorf("fetch origin %s: %w", branch, err)
	}
	return countedBaseState(ctx, g, branch, "FETCH_HEAD", "origin/"+branch)
}

func localBaseState(ctx context.Context, g gitexec.Git, branch string, main mainsource.Main) (baseState, error) {
	return countedBaseState(ctx, g, branch, main.Ref, main.Name)
}

func countedBaseState(ctx context.Context, g gitexec.Git, branch, ref, against string) (baseState, error) {
	counts, err := g.Output(ctx, "rev-list", "--left-right", "--count", "HEAD..."+ref)
	if err != nil {
		return baseState{}, fmt.Errorf("count divergence against %s: %w", against, err)
	}
	ahead, behind, err := parseLeftRightCount(counts)
	if err != nil {
		return baseState{}, err
	}
	return baseState{Branch: branch, Ahead: ahead, Behind: behind, Against: against}, nil
}

func hasRemoteOrigin(remotes string) bool {
	for _, r := range strings.Fields(remotes) {
		if r == "origin" {
			return true
		}
	}
	return false
}

func parseLeftRightCount(out string) (ahead, behind int, err error) {
	fields := strings.Fields(out)
	if len(fields) != 2 {
		return 0, 0, fmt.Errorf("unexpected rev-list --count output %q", out)
	}
	if ahead, err = strconv.Atoi(fields[0]); err != nil {
		return 0, 0, fmt.Errorf("parse ahead count %q: %w", fields[0], err)
	}
	if behind, err = strconv.Atoi(fields[1]); err != nil {
		return 0, 0, fmt.Errorf("parse behind count %q: %w", fields[1], err)
	}
	return ahead, behind, nil
}

func checkBaseDivergence(o resolved) CheckResult {
	const name = "base-divergence"

	ctx, cancel := context.WithTimeout(context.Background(), baseDivergenceTimeout)
	defer cancel()

	st, err := baseDivergenceProbe(ctx, o.projectRoot)
	if err != nil {
		return CheckResult{
			Name:    name,
			Level:   LevelWarn,
			Message: "base vs origin UNVERIFIED",
			Detail: fmt.Sprintf("could not compare %s against origin: %v\n"+
				"lanes may be cut from a stale base; run `%s` if the base is behind",
				o.projectRoot, err, reconcileCommand),
		}
	}
	if st.Skipped {
		return CheckResult{
			Name:    name,
			Level:   LevelPass,
			Message: "base divergence not applicable",
			Detail:  st.Reason,
		}
	}
	if st.Behind > 0 {
		return CheckResult{
			Name:    name,
			Level:   LevelHalt,
			Message: fmt.Sprintf("local %s is %d commit(s) behind %s", st.Branch, st.Behind, st.Against),
			Detail: fmt.Sprintf(
				"every lane in this batch would be cut from a stale base and its ship would be rejected at push (GIT_PUSH_REJECTED).\n"+
					"local %s: %d ahead / %d behind %s.\n"+
					"reconcile first: `%s`",
				st.Branch, st.Ahead, st.Behind, st.Against, reconcileCommand),
		}
	}
	return CheckResult{
		Name:    name,
		Level:   LevelPass,
		Message: fmt.Sprintf("base %s is up to date with %s", st.Branch, st.Against),
		Detail:  fmt.Sprintf("%d ahead / 0 behind %s", st.Ahead, st.Against),
	}
}
