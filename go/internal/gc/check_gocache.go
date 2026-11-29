package gc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

type GoCacheSource struct {
	Dir  string
	Now  func() time.Time
	Held func(path string) (bool, error)

	DiskFree func(path string) (uint64, error)
}

type gocacheCheck struct{}

func (gocacheCheck) Name() string { return "gocache" }

func (gocacheCheck) Scope() CheckScope { return ScopeCycle }

func (src GoCacheSource) cycleTrimSkipped(cc CheckContext) bool {
	if cc.CycleID == "" || src.DiskFree == nil {
		return false
	}
	free, err := src.DiskFree(src.Dir)
	return cc.Policy.CacheTrimSkipped(free, err)
}

func (src GoCacheSource) bounds(pol Policy) GoCacheBounds {
	now := time.Now
	if src.Now != nil {
		now = src.Now
	}
	return GoCacheBounds{Now: now(), UnusedFor: time.Duration(pol.GoCacheTTLHours) * time.Hour, MaxBytes: pol.GoCacheMaxBytes()}
}

func goCacheItem(d goCacheDecision, rule string, now time.Time) CheckItem {
	evidence := fmt.Sprintf("size=%d age=%s", d.entry.size, now.Sub(d.entry.mtime))
	if d.err != nil {
		evidence += fmt.Sprintf("; spared: liveness unknown: %v", d.err)
	}
	return CheckItem{Subject: d.entry.path(), Action: string(d.action), Rule: rule, Evidence: evidence}
}

func (gocacheCheck) Scan(_ context.Context, cc CheckContext) ([]CheckItem, error) {
	src := cc.GoCache
	if src.Dir == "" || src.cycleTrimSkipped(cc) {
		return []CheckItem{}, nil
	}
	if _, err := os.Stat(src.Dir); err != nil {
		return nil, fmt.Errorf("go build cache %s: %w", src.Dir, err)
	}
	entries, errs := listGoCache(src.Dir)
	if len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "; "))
	}
	sortLeastRecentlyUsedFirst(entries)
	b := src.bounds(cc.Policy)
	unused, rest := splitUnused(entries, b)
	items := []CheckItem{}
	for _, e := range unused {
		action, err := decideHold(e.path(), src.Held)
		items = append(items, goCacheItem(goCacheDecision{entry: e, action: action, err: err}, "gocache.age", b.Now))
	}
	for _, d := range decideOverCap(rest, b, src.Held) {
		items = append(items, goCacheItem(d, "gocache.cap", b.Now))
	}
	return items, nil
}

func (gocacheCheck) Apply(_ context.Context, cc CheckContext) error {
	src := cc.GoCache
	if src.Dir == "" || src.cycleTrimSkipped(cc) {
		return nil
	}
	if _, err := os.Stat(src.Dir); err != nil {
		return fmt.Errorf("go build cache %s: %w", src.Dir, err)
	}
	rep := TrimGoCache(src.Dir, src.bounds(cc.Policy), os.RemoveAll, SparingHeld(src.Held))
	var failures []string
	for _, e := range rep.Errors {
		if !strings.HasPrefix(e, "spared ") {
			failures = append(failures, e)
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}
