// Package critpath finds the critical path of one span tree: the spans that set the end of the root, their exclusive times, the slack of the off-path spans and the potential improvement of the on-path spans.
package critpath

import (
	"fmt"
	"sort"
	"time"
)

type Span struct {
	ID     string
	Parent string
	Start  time.Time
	End    time.Time
	Async  bool
}

type Node struct {
	ID          string
	Start       time.Time
	End         time.Time
	Exclusive   time.Duration
	Improvement time.Duration
}

type Off struct {
	ID        string
	SkippedBy string
	Slack     time.Duration
}

type Result struct {
	Path      []Node
	Off       []Off
	Async     []string
	Truncated int
	Dropped   int
	Trimmed   int
}

type entry struct {
	id         string
	start, end time.Time
	async      bool
}

type skip struct {
	child, by *entry
}

type walker struct {
	children  map[string][]*entry
	allowance time.Duration
	res       Result
}

func Analyze(spans []Span, rootID string, allowance time.Duration) (Result, error) {
	if allowance < 0 {
		return Result{}, fmt.Errorf("critpath: negative overlap allowance %v", allowance)
	}
	entries, err := index(spans)
	if err != nil {
		return Result{}, err
	}
	root, ok := entries[rootID]
	if !ok {
		return Result{}, fmt.Errorf("critpath: root span %q is not in the tree", rootID)
	}
	w := &walker{children: map[string][]*entry{}, allowance: allowance}
	for _, s := range spans {
		if s.ID != rootID {
			w.children[s.Parent] = append(w.children[s.Parent], entries[s.ID])
		}
	}
	w.walk(root, 0)
	return w.res, nil
}

func index(spans []Span) (map[string]*entry, error) {
	entries := make(map[string]*entry, len(spans))
	for _, s := range spans {
		if s.End.Before(s.Start) {
			return nil, fmt.Errorf("critpath: span %q ends before it starts", s.ID)
		}
		if _, dup := entries[s.ID]; dup {
			return nil, fmt.Errorf("critpath: duplicate span id %q", s.ID)
		}
		entries[s.ID] = &entry{id: s.ID, start: s.Start, end: s.End, async: s.Async}
	}
	return entries, nil
}

func (w *walker) walk(n *entry, improvement time.Duration) {
	idx := len(w.res.Path)
	w.res.Path = append(w.res.Path, Node{ID: n.id, Start: n.start, End: n.end, Improvement: improvement})
	chosen, skips := w.pick(w.sanitizeSyncChildren(n))
	w.res.Off = append(w.res.Off, offEntries(skips)...)
	exclusive := n.end.Sub(n.start)
	for _, c := range chosen {
		exclusive -= c.end.Sub(c.start)
	}
	w.res.Path[idx].Exclusive = exclusive
	for _, c := range chosen {
		w.walk(c, improvementOf(c, skips))
	}
}

func (w *walker) sanitizeSyncChildren(n *entry) []*entry {
	var kept []*entry
	for _, c := range w.children[n.id] {
		if c.end.Before(n.start) || c.start.After(n.end) {
			w.res.Dropped++
			continue
		}
		w.truncate(c, n)
		if c.async {
			w.res.Async = append(w.res.Async, c.id)
			continue
		}
		kept = append(kept, c)
	}
	sort.Slice(kept, func(i, j int) bool {
		if !kept[i].end.Equal(kept[j].end) {
			return kept[i].end.After(kept[j].end)
		}
		return kept[i].id < kept[j].id
	})
	return kept
}

func (w *walker) truncate(c, parent *entry) {
	truncated := false
	if c.start.Before(parent.start) {
		c.start, truncated = parent.start, true
	}
	if c.end.After(parent.end) {
		c.end, truncated = parent.end, true
	}
	if truncated {
		w.res.Truncated++
	}
}

func (w *walker) pick(sorted []*entry) ([]*entry, []skip) {
	if len(sorted) == 0 {
		return nil, nil
	}
	lfc := sorted[0]
	chosen := []*entry{lfc}
	var skips []skip
	for _, c := range sorted[1:] {
		if c.end.After(lfc.start.Add(w.allowance)) {
			skips = append(skips, skip{child: c, by: lfc})
			continue
		}
		w.trim(c, lfc)
		chosen = append(chosen, c)
		lfc = c
	}
	return chosen, skips
}

func (w *walker) trim(c, lfc *entry) {
	if !c.end.After(lfc.start) {
		return
	}
	c.end = lfc.start
	if c.start.After(c.end) {
		c.start = c.end
	}
	w.res.Trimmed++
}

func offEntries(skips []skip) []Off {
	out := make([]Off, 0, len(skips))
	for _, s := range skips {
		out = append(out, Off{ID: s.child.id, SkippedBy: s.by.id, Slack: nonNegative(s.by.end.Sub(s.child.end))})
	}
	return out
}

func improvementOf(s *entry, skips []skip) time.Duration {
	var latest *entry
	for _, k := range skips {
		if k.by == s && (latest == nil || k.child.end.After(latest.end)) {
			latest = k.child
		}
	}
	if latest == nil {
		return s.end.Sub(s.start)
	}
	return nonNegative(s.end.Sub(latest.end))
}

func nonNegative(d time.Duration) time.Duration {
	if d < 0 {
		return 0
	}
	return d
}
