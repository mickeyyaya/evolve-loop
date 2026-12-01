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
	Dir string
	Now func() time.Time
}

type gocacheCheck struct{}

func (gocacheCheck) Name() string { return "gocache" }

func (src GoCacheSource) bounds(pol Policy) GoCacheBounds {
	now := time.Now
	if src.Now != nil {
		now = src.Now
	}
	return GoCacheBounds{Now: now(), UnusedFor: time.Duration(pol.GoCacheTTLHours) * time.Hour, MaxBytes: pol.GoCacheMaxBytes()}
}

func goCacheItem(e goCacheEntry, rule string, now time.Time) CheckItem {
	evidence := fmt.Sprintf("size=%d age=%s", e.size, now.Sub(e.mtime))
	return CheckItem{Subject: e.path(), Action: string(tempActionRemove), Rule: rule, Evidence: evidence}
}

func (gocacheCheck) Scan(_ context.Context, cc CheckContext) ([]CheckItem, error) {
	src := cc.GoCache
	if src.Dir == "" {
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
		items = append(items, goCacheItem(e, "gocache.age", b.Now))
	}
	for _, e := range leastRecentlyUsedOverCap(rest, b) {
		items = append(items, goCacheItem(e, "gocache.cap", b.Now))
	}
	return items, nil
}

func (gocacheCheck) Apply(_ context.Context, cc CheckContext) error {
	src := cc.GoCache
	if src.Dir == "" {
		return nil
	}
	if _, err := os.Stat(src.Dir); err != nil {
		return fmt.Errorf("go build cache %s: %w", src.Dir, err)
	}
	rep := TrimGoCache(src.Dir, src.bounds(cc.Policy), os.RemoveAll)
	if len(rep.Errors) > 0 {
		return errors.New(strings.Join(rep.Errors, "; "))
	}
	return nil
}
