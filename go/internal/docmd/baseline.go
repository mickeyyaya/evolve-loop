package docmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

type Baseline map[string][]string

type Row struct {
	Doc string
	Key string
}

type Verdict[T any] struct {
	Outside   []T
	Stale     []Row
	Baselined int
}

type Authority struct {
	Path   string
	Hint   string
	AtBase func(string) ([]byte, error)
	OnDisk func(string) ([]byte, error)
}

func ParseBaseline(body []byte, label string) (Baseline, error) {
	var baseline Baseline
	if err := json.Unmarshal(body, &baseline); err != nil {
		return nil, fmt.Errorf("docmd: parse %s: %w", label, err)
	}
	return baseline, nil
}

func (b Baseline) Lists(row Row) bool {
	for _, key := range b[row.Doc] {
		if key == row.Key {
			return true
		}
	}
	return false
}

func Judge[T any](items []T, rowOf func(T) Row, baseline Baseline) Verdict[T] {
	var verdict Verdict[T]
	live := map[Row]bool{}
	for _, item := range items {
		row := rowOf(item)
		live[row] = true
		if baseline.Lists(row) {
			verdict.Baselined++
		} else {
			verdict.Outside = append(verdict.Outside, item)
		}
	}
	for doc, keys := range baseline {
		for _, key := range keys {
			if row := (Row{Doc: doc, Key: key}); !live[row] {
				verdict.Stale = append(verdict.Stale, row)
			}
		}
	}
	sort.Slice(verdict.Stale, func(i, j int) bool {
		a, b := verdict.Stale[i], verdict.Stale[j]
		return a.Doc < b.Doc || (a.Doc == b.Doc && a.Key < b.Key)
	})
	return verdict
}

func (v Verdict[T]) Within(docs []string) Verdict[T] {
	inside := map[string]bool{}
	for _, doc := range docs {
		inside[doc] = true
	}
	var stale []Row
	for _, row := range v.Stale {
		if inside[row.Doc] {
			stale = append(stale, row)
		}
	}
	v.Stale = stale
	return v
}

func (v Verdict[T]) StaleProblems(relPath string) []string {
	var problems []string
	for _, row := range v.Stale {
		problems = append(problems, fmt.Sprintf("%s: baseline row %s is stale; remove it from %s", row.Doc, row.Key, relPath))
	}
	return problems
}

func GrownAgainst(a Authority) (string, error) {
	listing, err := a.AtBase(a.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	before, err := ParseBaseline(listing, a.Path+" at the base")
	if err != nil {
		return "", err
	}
	body, err := a.OnDisk(a.Path)
	if err != nil {
		return "", err
	}
	after, err := ParseBaseline(body, a.Path)
	if err != nil {
		return "", err
	}
	var grown []string
	for doc, keys := range after {
		for _, key := range keys {
			if !before.Lists(Row{Doc: doc, Key: key}) {
				grown = append(grown, fmt.Sprintf("%s: baseline row %s is not in the baseline at the base; a baseline only shrinks, so %s", doc, key, a.Hint))
			}
		}
	}
	sort.Strings(grown)
	return strings.Join(grown, "\n"), nil
}
