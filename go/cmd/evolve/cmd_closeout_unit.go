package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/dossier"
	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/recoveryretro"
)

const (
	closeoutClass        = "bookkeeping"
	closeoutBranchPrefix = "bookkeeping/closeout-"
	closeoutTimeLayout   = "20060102T150405Z"
	closeoutFileMode     = "100644"
	absentTip            = "0000000000000000000000000000000000000000"
)

var errCloseoutRefused = errors.New("refused")

var localCloseoutEnv = productionIntegrationEnv

func onlyBookkeepingPaths(changed []string) bool {
	return len(changed) > 0 && !slices.ContainsFunc(changed, func(p string) bool {
		return !strings.HasPrefix(p, dossier.Home+"/") && !strings.HasPrefix(p, recoveryretro.DocsHome+"/")
	})
}

func closeoutBinder(ev integration.Evidence) (integration.AuditBinding, error) {
	return integration.ClassBinding(ev, closeoutClass, onlyBookkeepingPaths)
}

type closeoutItem struct {
	name  string
	pair  dossier.CloseoutPair
	clear func() error
}

type closeoutBacklog struct {
	items      []closeoutItem
	unreadable []string
}

type closeoutPass struct {
	published int
	refused   []string
}

func pendingCloseouts(root string, warn io.Writer) (closeoutBacklog, error) {
	var backlog closeoutBacklog
	cycles, _, err := dossier.ListPending(root)
	if err != nil {
		return closeoutBacklog{}, err
	}
	for _, n := range cycles {
		name := fmt.Sprintf("cycle-%d", n)
		pair, err := dossier.LoadPending(root, n)
		if err != nil {
			fmt.Fprintf(warn, "[dossier-publish] ERROR cycle %d: %v; the pair stays pending\n", n, err)
			backlog.unreadable = append(backlog.unreadable, name)
			continue
		}
		backlog.items = append(backlog.items, closeoutItem{name: name, pair: pair, clear: func() error { return dossier.ClearPending(root, n) }})
	}
	bases, err := recoveryretro.PendingBases(root, warn)
	if err != nil {
		return closeoutBacklog{}, err
	}
	for _, base := range bases {
		pair, err := recoveryretro.LoadPending(root, base)
		if err != nil {
			fmt.Fprintf(warn, "[retrospective-publish] ERROR %s: %v; the pair stays pending\n", base, err)
			backlog.unreadable = append(backlog.unreadable, base)
			continue
		}
		backlog.items = append(backlog.items, closeoutItem{name: base, pair: pair, clear: func() error { return recoveryretro.ClearPending(root, base) }})
	}
	return backlog, nil
}

func publishLocalCloseouts(root string, warn io.Writer) (handled bool, pass closeoutPass, err error) {
	main, err := mainsource.Resolve(context.Background(), root)
	if err != nil || main.Source != policy.MainSourceLocal {
		return err != nil, closeoutPass{}, err
	}
	pass, err = publishCloseoutUnit(localCloseoutEnv(root, time.Now()), main, warn)
	return true, pass, err
}

type closeoutUnit struct {
	git        gitexec.Git
	main       string
	mainSource string
	branch     string
	tip        string
	oldTip     string
	scratch    string
	now        time.Time
	hasUnit    bool
	appended   int
}

func publishCloseoutUnit(env integrationEnv, main mainsource.Main, warn io.Writer) (closeoutPass, error) {
	ctx := context.Background()
	backlog, err := pendingCloseouts(env.Root, warn)
	pass := closeoutPass{refused: backlog.unreadable}
	if err != nil || len(backlog.items) == 0 {
		return pass, err
	}
	scratch, err := env.MkTemp("", "evolve-closeout-")
	if err != nil {
		return pass, err
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	u := closeoutUnit{git: env.CloseoutGit, main: main.Ref, mainSource: main.Source, scratch: scratch, now: env.Now}
	if err := u.open(ctx, env.Root); err != nil {
		return pass, err
	}
	var cleared []closeoutItem
	var fatal error
	for _, item := range backlog.items {
		err := u.add(ctx, item.pair)
		if errors.Is(err, errCloseoutRefused) {
			fmt.Fprintf(warn, "[dossier-publish] ERROR %s: %v; the pair stays pending\n", item.name, err)
			pass.refused = append(pass.refused, item.name)
			continue
		}
		if err != nil {
			fatal = fmt.Errorf("%s: %w", item.name, err)
			break
		}
		cleared = append(cleared, item)
	}
	if err := u.settle(ctx, env, warn); err != nil {
		return pass, errors.Join(fatal, err)
	}
	for _, item := range cleared {
		if err := item.clear(); err != nil {
			fatal = errors.Join(fatal, fmt.Errorf("%s is published, but its pending copy remains: %w", item.name, err))
		}
	}
	pass.published = len(cleared)
	return pass, fatal
}

func (u *closeoutUnit) open(ctx context.Context, root string) error {
	listed, err := u.git.Output(ctx, "for-each-ref", "--sort=-refname", "--format=%(refname:short)", "refs/heads/bookkeeping/")
	if err != nil {
		return err
	}
	for _, branch := range strings.Fields(listed) {
		if !strings.HasPrefix(branch, closeoutBranchPrefix) {
			continue
		}
		tip, err := u.git.Output(ctx, "rev-parse", "--verify", "refs/heads/"+branch)
		if err != nil {
			return err
		}
		rec, found := integration.FindConsoleRecord(root, integration.BranchRef(branch))
		_, _, merged, err := u.git.Capture(ctx, "merge-base", "--is-ancestor", tip, u.main)
		if err != nil {
			return err
		}
		if (found && rec.LandedLocal()) || merged == 0 {
			continue
		}
		u.branch, u.tip, u.oldTip, u.hasUnit = branch, tip, tip, true
		return nil
	}
	tip, err := u.git.Output(ctx, "rev-parse", "--verify", u.main)
	if err != nil {
		return err
	}
	name, err := u.freeBranch(ctx, closeoutBranchPrefix+u.now.UTC().Format(closeoutTimeLayout))
	if err != nil {
		return err
	}
	u.branch = name
	u.tip, u.oldTip = tip, absentTip
	return nil
}

func (u *closeoutUnit) freeBranch(ctx context.Context, base string) (string, error) {
	name := base
	for n := 2; ; n++ {
		_, _, code, err := u.git.Capture(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+name)
		if err != nil {
			return "", err
		}
		if code != 0 {
			return name, nil
		}
		name = fmt.Sprintf("%s-%d", base, n)
	}
}

func (u *closeoutUnit) blob(ctx context.Context, f dossier.CloseoutFile) (string, error) {
	file := filepath.Join(u.scratch, filepath.Base(f.Path))
	if err := os.WriteFile(file, f.Data, 0o600); err != nil {
		return "", err
	}
	return u.git.Output(ctx, "hash-object", "-w", "--", file)
}

func (u *closeoutUnit) holds(ctx context.Context, f dossier.CloseoutFile, blob string) (bool, error) {
	for _, ref := range []string{u.tip, u.main} {
		got, _, code, err := u.git.Capture(ctx, "rev-parse", "--verify", "--quiet", ref+":"+f.Path)
		if err != nil {
			return false, err
		}
		if code != 0 {
			continue
		}
		if strings.TrimSpace(got) != blob {
			return false, fmt.Errorf("%w: %s on %s differs from the pending copy", errCloseoutRefused, f.Path, ref)
		}
		return true, nil
	}
	return false, nil
}

func (u *closeoutUnit) add(ctx context.Context, pair dossier.CloseoutPair) error {
	blobs := make([]string, len(pair.Files))
	held := 0
	for i, f := range pair.Files {
		blob, err := u.blob(ctx, f)
		if err != nil {
			return err
		}
		blobs[i] = blob
		ok, err := u.holds(ctx, f, blob)
		if err != nil {
			return err
		}
		if ok {
			held++
		}
	}
	if held == len(pair.Files) {
		return nil
	}
	if held > 0 {
		return fmt.Errorf("%w: the unit holds half of the pair", errCloseoutRefused)
	}
	adds := [][]string{{"read-tree", u.tip}}
	for i, f := range pair.Files {
		adds = append(adds, []string{"update-index", "--add", "--cacheinfo", closeoutFileMode + "," + blobs[i] + "," + f.Path})
	}
	tree, err := u.git.TreeOfIndexCopy(ctx, adds...)
	if err != nil {
		return err
	}
	commit, err := u.git.Output(ctx, "commit-tree", tree, "-p", u.tip, "-m", pair.Subject)
	if err != nil {
		return err
	}
	u.tip = commit
	u.appended++
	return nil
}

func (u *closeoutUnit) settle(ctx context.Context, env integrationEnv, warn io.Writer) error {
	if u.appended == 0 && !u.hasUnit {
		return nil
	}
	if u.appended > 0 {
		if err := u.git.Run(ctx, "update-ref", "refs/heads/"+u.branch, u.tip, u.oldTip); err != nil {
			return err
		}
	}
	if rec, found := integration.FindConsoleRecord(env.Root, integration.BranchRef(u.branch)); found && rec.EndsAt(u.tip) {
		return nil
	}
	train, _ := env.train(env.Root, u.mainSource, warn)
	_, err := train.RecordBranch(ctx, u.branch, closeoutBinder)
	return err
}
