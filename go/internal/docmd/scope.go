package docmd

import (
	"errors"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

type Scope struct {
	Dir       string
	Recursive bool
}

var Record = []Scope{
	{"docs/architecture", true},
	{"docs/incidents", true},
	{"docs/conventions", true},
	{"docs/operations", true},
	{"skills", true},
	{"agents", false},
}

func Contains(scopes []Scope, rel string) bool {
	if !strings.HasSuffix(rel, ".md") {
		return false
	}
	for _, sc := range scopes {
		rest, ok := strings.CutPrefix(rel, sc.Dir+"/")
		if ok && (sc.Recursive || !strings.Contains(rest, "/")) {
			return true
		}
	}
	return false
}

func Walk(root string, scopes []Scope) ([]string, error) {
	var docs []string
	slashRoot := filepath.ToSlash(root) + "/"
	for _, sc := range scopes {
		base := filepath.Join(root, filepath.FromSlash(sc.Dir))
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel := strings.TrimPrefix(filepath.ToSlash(path), slashRoot)
			if !d.IsDir() && Contains(scopes, rel) {
				docs = append(docs, rel)
			}
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	sort.Strings(docs)
	return docs, nil
}
