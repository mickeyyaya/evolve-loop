// Package inboxstamps lands the loop's own writes to tracked inbox items in the plane, so they never block a sync with origin.
package inboxstamps

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxmover"
)

const (
	Pathspec       = ".evolve/inbox/"
	keptMessage    = "chore(inbox): the loop's inbox stamps from the plane"
	replayMessage  = "chore(inbox): the loop's inbox stamps replayed onto origin's edits"
	moveMessage    = "chore(inbox): the loop's quarantine moves from the plane"
	quarantineDir  = Pathspec + "quarantine/"
	consumedDir    = Pathspec + "consumed/"
	processedDir   = Pathspec + "processed/"
	statusCodeSize = 3
)

type Git interface {
	Capture(ctx context.Context, args ...string) (stdout, stderr string, exitCode int, err error)
}

var ErrNoPlaneLock = errors.New("inboxstamps: the inbox commit has no plane write lock")

type PlaneLock func(ctx context.Context) (release func(), err error)

type Stamp struct {
	Path    string
	Set     map[string]json.RawMessage
	Removed []string
}

type Partition struct {
	Stamps  []Stamp
	Claimed []Claimed
	Moved   []Move
	Other   []string
}

type Move struct {
	Path           string
	QuarantinePath string
}

type Plan struct {
	Kept       []Stamp
	Retired    []Stamp
	Replay     []Stamp
	Superseded []Stamp
	Dropped    []Dropped
	prepared   []Stamp
}

type Dropped struct {
	Path  string
	Key   string
	Value json.RawMessage
}

func Classify(ctx context.Context, g Git) (Partition, error) {
	out, err := output(ctx, g, "status", "--porcelain", "-z", "--no-renames", "--untracked-files=no")
	if err != nil {
		return Partition{}, err
	}
	root, err := output(ctx, g, "rev-parse", "--show-toplevel")
	if err != nil {
		return Partition{}, err
	}
	tree := worktree{root: strings.TrimSpace(root)}
	tree.claims = claimsByName(tree.root)
	var partition Partition
	for _, entry := range strings.Split(out, "\x00") {
		if len(entry) <= statusCodeSize {
			continue
		}
		path := entry[statusCodeSize:]
		stamp, ok, err := tree.lifecycleOnlyChange(ctx, g, entry[:2], path)
		if err == nil && !ok {
			stamp, ok, err = tree.consoleEdit(ctx, g, entry[:2], path)
		}
		if err != nil {
			return Partition{}, err
		}
		claimed, held := tree.claimOf(entry[:2], path)
		moved, isMove, err := tree.quarantineMove(ctx, g, entry[:2], path)
		if err != nil {
			return Partition{}, err
		}
		switch {
		case ok:
			partition.Stamps = append(partition.Stamps, stamp)
		case held:
			partition.Claimed = append(partition.Claimed, claimed)
		case isMove:
			partition.Moved = append(partition.Moved, moved)
		default:
			partition.Other = append(partition.Other, path)
		}
	}
	return partition, nil
}

type worktree struct {
	root   string
	claims map[string]string
}

func (w worktree) lifecycleOnlyChange(ctx context.Context, g Git, status, path string) (Stamp, bool, error) {
	return w.editBetween(ctx, g, status, path, inboxmover.IsMoverWritten)
}

func (w worktree) consoleEdit(ctx context.Context, g Git, status, path string) (Stamp, bool, error) {
	return w.editBetween(ctx, g, status, path, consoleEditable)
}

func (w worktree) editBetween(ctx context.Context, g Git, status, path string, writable func(string) bool) (Stamp, bool, error) {
	if !strings.HasPrefix(path, Pathspec) || !isModification(status) {
		return Stamp{}, false, nil
	}
	head, headOK, err := itemAt(ctx, g, "HEAD", path)
	if err != nil || !headOK {
		return Stamp{}, false, err
	}
	now, ok := decodeFields(w.read(path))
	if !ok {
		return Stamp{}, false, nil
	}
	stamp, ok := stampBetween(path, head, now, writable)
	return stamp, ok && len(stamp.Set)+len(stamp.Removed) > 0, nil
}

func consoleEditable(key string) bool {
	return inboxbatch.RoleOf(key).Owner != inboxbatch.AuthorOwned
}

func stampBetween(path string, head, now map[string]json.RawMessage, writable func(string) bool) (Stamp, bool) {
	stamp := Stamp{Path: path, Set: map[string]json.RawMessage{}}
	for _, key := range changedKeys(head, now) {
		if !writable(key) || (inboxbatch.RoleOf(key).IsGrowOnly() && !grows(head[key], now[key])) {
			return Stamp{}, false
		}
		if value, present := now[key]; present {
			stamp.Set[key] = value
		} else {
			stamp.Removed = append(stamp.Removed, key)
		}
	}
	return stamp, true
}

func (w worktree) quarantineMove(ctx context.Context, g Git, status, path string) (Move, bool, error) {
	if status != " D" || filepath.Dir(path) != filepath.Clean(Pathspec) {
		return Move{}, false, nil
	}
	candidates := w.decodedCandidates(filepath.Base(path))
	if len(candidates) == 0 {
		return Move{}, false, nil
	}
	head, headOK, err := itemAt(ctx, g, "HEAD", path)
	if err != nil || !headOK {
		return Move{}, false, err
	}
	for _, c := range candidates {
		if _, ok := stampBetween(path, head, c.fields, inboxmover.IsMoverWritten); ok {
			return Move{Path: path, QuarantinePath: c.path}, true, nil
		}
	}
	return Move{}, false, nil
}

type moveCandidate struct {
	path   string
	fields map[string]json.RawMessage
}

func (w worktree) decodedCandidates(base string) []moveCandidate {
	paths := append([]string{quarantineDir + base, consumedDir + base}, w.processedCopies(base)...)
	var out []moveCandidate
	for _, to := range paths {
		if now, ok := decodeFields(w.read(to)); ok {
			out = append(out, moveCandidate{path: to, fields: now})
		}
	}
	return out
}

func (w worktree) processedCopies(base string) []string {
	var copies []string
	_ = filepath.WalkDir(filepath.Join(w.root, processedDir), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		if name == base || strings.HasSuffix(name, "-"+base) {
			rel, _ := filepath.Rel(w.root, p)
			copies = append(copies, filepath.ToSlash(rel))
		}
		return nil
	})
	return copies
}

func CommitMoves(ctx context.Context, g Git, lock PlaneLock, moves []Move) error {
	if len(moves) == 0 {
		return nil
	}
	var added, paths []string
	for _, move := range moves {
		paths = append(paths, move.Path)
		if !strings.HasPrefix(move.QuarantinePath, processedDir) {
			added = append(added, move.QuarantinePath)
			paths = append(paths, move.QuarantinePath)
		}
	}
	return withPlaneLock(ctx, lock, func() error {
		if len(added) > 0 {
			if err := run(ctx, g, append([]string{"add", "--"}, added...)...); err != nil {
				return err
			}
		}
		return commitUnlocked(ctx, g, moveMessage, paths)
	})
}

func grows(before, after json.RawMessage) bool {
	var was, is []string
	if json.Unmarshal(after, &is) != nil || (before != nil && json.Unmarshal(before, &was) != nil) {
		return false
	}
	for _, path := range was {
		if !slices.Contains(is, path) {
			return false
		}
	}
	return true
}

func isModification(status string) bool {
	return strings.Contains(status, "M") && strings.Trim(status, "M ") == ""
}

func changedKeys(before, after map[string]json.RawMessage) []string {
	keys := slices.Concat(slices.Collect(maps.Keys(before)), slices.Collect(maps.Keys(after)))
	slices.Sort(keys)
	return slices.DeleteFunc(slices.Compact(keys), func(key string) bool {
		a, inBefore := before[key]
		b, inAfter := after[key]
		return inBefore == inAfter && jsonEqual(a, b)
	})
}

func PlanAgainst(ctx context.Context, g Git, stamps []Stamp, remoteRef string) (Plan, error) {
	if len(stamps) == 0 {
		return Plan{}, nil
	}
	changedOnRemote, err := ChangedOnRemote(ctx, g, remoteRef)
	if err != nil {
		return Plan{}, err
	}
	base, err := output(ctx, g, "merge-base", "HEAD", remoteRef)
	if err != nil {
		return Plan{}, err
	}
	remote := remoteSide{g: g, base: strings.TrimSpace(base), ref: remoteRef}
	var plan Plan
	for _, stamp := range stamps {
		if !changedOnRemote[stamp.Path] {
			plan.Kept = append(plan.Kept, stamp)
			continue
		}
		origin, err := remote.itemAt(ctx, stamp.Path)
		if err != nil {
			return Plan{}, err
		}
		plan.sortChanged(stamp, origin)
	}
	return plan, nil
}

type remoteSide struct {
	g         Git
	base, ref string
}

type remoteItem struct {
	atBase, now map[string]json.RawMessage
	present     bool
}

func (r remoteSide) itemAt(ctx context.Context, path string) (remoteItem, error) {
	now, present, err := itemAt(ctx, r.g, r.ref, path)
	if err != nil {
		return remoteItem{}, err
	}
	atBase, _, err := itemAt(ctx, r.g, r.base, path)
	if err != nil {
		return remoteItem{}, err
	}
	return remoteItem{atBase: atBase, now: now, present: present}, nil
}

func (p *Plan) sortChanged(stamp Stamp, origin remoteItem) {
	p.prepared = append(p.prepared, stamp)
	replay := withoutFieldsOriginChanged(stamp, origin)
	if origin.present {
		p.Dropped = append(p.Dropped, droppedFrom(stamp, replay)...)
	}
	switch {
	case !origin.present:
		p.Retired = append(p.Retired, stamp)
	case len(replay.Set)+len(replay.Removed) == 0:
		p.Superseded = append(p.Superseded, stamp)
	default:
		p.Replay = append(p.Replay, replay)
	}
}

func droppedFrom(stamp, replay Stamp) []Dropped {
	var dropped []Dropped
	for _, key := range slices.Sorted(maps.Keys(stamp.Set)) {
		if _, carried := replay.Set[key]; !carried {
			dropped = append(dropped, Dropped{Path: stamp.Path, Key: key, Value: stamp.Set[key]})
		}
	}
	for _, key := range stamp.Removed {
		if !slices.Contains(replay.Removed, key) {
			dropped = append(dropped, Dropped{Path: stamp.Path, Key: key})
		}
	}
	return dropped
}

func withoutFieldsOriginChanged(stamp Stamp, origin remoteItem) Stamp {
	originChanged := changedKeys(origin.atBase, origin.now)
	kept := Stamp{Path: stamp.Path, Set: map[string]json.RawMessage{}}
	for key, value := range stamp.Set {
		if !slices.Contains(originChanged, key) {
			kept.Set[key] = value
		}
	}
	for _, key := range stamp.Removed {
		if !slices.Contains(originChanged, key) {
			kept.Removed = append(kept.Removed, key)
		}
	}
	return kept
}

func (p Plan) Prepare(ctx context.Context, g Git) error {
	paths := Paths(p.prepared)
	if len(paths) == 0 {
		return nil
	}
	return run(ctx, g, append([]string{"restore", "--source=HEAD", "--staged", "--worktree", "--"}, paths...)...)
}

func (p Plan) CommitKept(ctx context.Context, g Git, lock PlaneLock) error {
	return commitPaths(ctx, g, lock, keptMessage, Paths(p.Kept))
}

func (p Plan) ApplyReplay(root string) error {
	return applyStamps(root, p.Replay)
}

func (p Plan) Restore(root string) error {
	return applyStamps(root, p.prepared)
}

func applyStamps(root string, stamps []Stamp) error {
	var failures []error
	for _, stamp := range stamps {
		err := inboxmover.UpdateItemJSON(filepath.Join(root, stamp.Path), func(item map[string]json.RawMessage) {
			maps.Copy(item, stamp.Set)
			for _, key := range stamp.Removed {
				delete(item, key)
			}
		})
		if err != nil {
			failures = append(failures, fmt.Errorf("apply the stamp on %s: %w", stamp.Path, err))
		}
	}
	return errors.Join(failures...)
}

func (p Plan) HoldKept(sink core.BookkeepingSink) error {
	return holdStamps(sink, Paths(p.Kept), keptMessage)
}

func (p Plan) HoldReplay(sink core.BookkeepingSink) error {
	return holdStamps(sink, Paths(p.Replay), replayMessage)
}

func holdStamps(sink core.BookkeepingSink, paths []string, message string) error {
	if len(paths) == 0 {
		return nil
	}
	entry := core.BookkeepingEntry{Kind: core.BookkeepingInboxStamp, Paths: paths, Message: message}
	if err := sink.Add(entry); err != nil {
		return fmt.Errorf("hold the inbox stamps for the bookkeeping batch: %w", err)
	}
	return nil
}

func (p Plan) CommitReplay(ctx context.Context, g Git, lock PlaneLock) error {
	return commitPaths(ctx, g, lock, replayMessage, Paths(p.Replay))
}

func ChangedOnRemote(ctx context.Context, g Git, remoteRef string) (map[string]bool, error) {
	out, err := output(ctx, g, "diff", "-z", "--no-renames", "--name-only", "HEAD..."+remoteRef, "--", Pathspec)
	if err != nil {
		return nil, err
	}
	changed := map[string]bool{}
	for _, path := range strings.Split(out, "\x00") {
		if path != "" {
			changed[path] = true
		}
	}
	return changed, nil
}

func Paths(stamps []Stamp) []string {
	paths := make([]string, len(stamps))
	for i, stamp := range stamps {
		paths[i] = stamp.Path
	}
	return paths
}

func commitPaths(ctx context.Context, g Git, lock PlaneLock, message string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	return withPlaneLock(ctx, lock, func() error { return commitUnlocked(ctx, g, message, paths) })
}

func commitUnlocked(ctx context.Context, g Git, message string, paths []string) error {
	return run(ctx, g, append([]string{"commit", "-q", "-m", message, "--"}, paths...)...)
}

func withPlaneLock(ctx context.Context, lock PlaneLock, fn func() error) error {
	if lock == nil {
		return ErrNoPlaneLock
	}
	release, err := lock(ctx)
	if err != nil {
		return fmt.Errorf("take the plane write lock for the inbox commit: %w", err)
	}
	defer release()
	return fn()
}

func itemAt(ctx context.Context, g Git, rev, path string) (map[string]json.RawMessage, bool, error) {
	if _, _, code, err := g.Capture(ctx, "cat-file", "-e", rev+":"+path); err != nil || code != 0 {
		return nil, false, err
	}
	body, err := output(ctx, g, "show", rev+":"+path)
	if err != nil {
		return nil, false, err
	}
	fields, ok := decodeFields([]byte(body))
	if !ok {
		return nil, false, fmt.Errorf("%s at %s is not a JSON object", path, rev)
	}
	return fields, true, nil
}

func (w worktree) read(path string) []byte {
	body, err := os.ReadFile(filepath.Join(w.root, path))
	if err != nil {
		return nil
	}
	return body
}

func decodeFields(body []byte) (map[string]json.RawMessage, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil || fields == nil {
		return nil, false
	}
	return fields, true
}

func jsonEqual(a, b json.RawMessage) bool {
	var valueA, valueB any
	if json.Unmarshal(a, &valueA) != nil || json.Unmarshal(b, &valueB) != nil {
		return bytes.Equal(a, b)
	}
	return reflect.DeepEqual(valueA, valueB)
}

func output(ctx context.Context, g Git, args ...string) (string, error) {
	stdout, stderr, code, err := g.Capture(ctx, args...)
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	if code != 0 {
		return "", fmt.Errorf("git %s: rc=%d: %s", args[0], code, strings.TrimSpace(stderr))
	}
	return stdout, nil
}

func run(ctx context.Context, g Git, args ...string) error {
	_, err := output(ctx, g, args...)
	return err
}

type commitChange struct {
	status, path string
}

func IsStampCommit(ctx context.Context, g Git, commit, subject string) (bool, error) {
	out, err := output(ctx, g, "diff-tree", "--no-commit-id", "-r", "--no-renames", "--name-status", "-z", commit)
	if err != nil {
		return false, err
	}
	changes := parseNameStatus(out)
	if len(changes) == 0 {
		return false, nil
	}
	switch subject {
	case keptMessage, replayMessage:
		return stampsOnly(ctx, g, commit, changes)
	case moveMessage:
		return movesOnly(ctx, g, commit, changes)
	}
	return false, nil
}

func parseNameStatus(out string) []commitChange {
	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	var changes []commitChange
	for i := 0; i+1 < len(fields); i += 2 {
		changes = append(changes, commitChange{status: fields[i], path: fields[i+1]})
	}
	return changes
}

func stampsOnly(ctx context.Context, g Git, commit string, changes []commitChange) (bool, error) {
	for _, c := range changes {
		if c.status != "M" || !strings.HasPrefix(c.path, Pathspec) || strings.HasPrefix(c.path, processedDir) {
			return false, nil
		}
		before, beforeOK, err := itemAt(ctx, g, commit+"^", c.path)
		if err != nil || !beforeOK {
			return false, err
		}
		after, afterOK, err := itemAt(ctx, g, commit, c.path)
		if err != nil || !afterOK {
			return false, err
		}
		stamp, ok := stampBetween(c.path, before, after, consoleEditable)
		if !ok || len(stamp.Set)+len(stamp.Removed) == 0 {
			return false, nil
		}
	}
	return true, nil
}

func movesOnly(ctx context.Context, g Git, commit string, changes []commitChange) (bool, error) {
	deleted := map[string]string{}
	for _, c := range changes {
		if c.status == "D" && filepath.Dir(c.path) == filepath.Clean(Pathspec) {
			deleted[filepath.Base(c.path)] = c.path
		}
	}
	moved := map[string]bool{}
	for _, c := range changes {
		base := filepath.Base(c.path)
		switch {
		case c.status == "D" && deleted[base] == c.path:
		case c.status == "A" && !moved[base] && (filepath.Dir(c.path) == filepath.Clean(quarantineDir) || filepath.Dir(c.path) == filepath.Clean(consumedDir)):
			moved[base] = true
			ok, err := movedItemMatches(ctx, g, commit, deleted[base], c.path)
			if err != nil || !ok {
				return false, err
			}
		default:
			return false, nil
		}
	}
	return true, nil
}

func movedItemMatches(ctx context.Context, g Git, commit, from, to string) (bool, error) {
	if from == "" {
		return false, nil
	}
	before, _, err := itemAt(ctx, g, commit+"^", from)
	if err != nil {
		return false, err
	}
	after, _, err := itemAt(ctx, g, commit, to)
	if err != nil {
		return false, err
	}
	_, ok := stampBetween(from, before, after, inboxmover.IsMoverWritten)
	return ok, nil
}
