package docrefs

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

type resolver struct {
	root    string
	counts  map[string]int
	anchors map[string]map[string]bool
}

func newResolver(root string) *resolver {
	return &resolver{root: root, counts: map[string]int{}, anchors: map[string]map[string]bool{}}
}

func (r *resolver) abs(rel string) string {
	return filepath.Join(r.root, filepath.FromSlash(rel))
}

func repoPath(p string) string {
	for _, dir := range moduleDirs {
		if strings.HasPrefix(p, dir+"/") {
			return "go/" + p
		}
	}
	return p
}

func (r *resolver) isFile(rel string) bool {
	info, err := os.Stat(r.abs(rel))
	return err == nil && !info.IsDir()
}

func (r *resolver) lineCount(rel string) (int, error) {
	if n, ok := r.counts[rel]; ok {
		return n, nil
	}
	body, err := os.ReadFile(r.abs(rel))
	if err != nil {
		return 0, err
	}
	n := bytes.Count(body, []byte("\n"))
	if len(body) > 0 && body[len(body)-1] != '\n' {
		n++
	}
	r.counts[rel] = n
	return n, nil
}

func (r *resolver) anchorSet(rel string) (map[string]bool, error) {
	if set, ok := r.anchors[rel]; ok {
		return set, nil
	}
	body, err := os.ReadFile(r.abs(rel))
	if err != nil {
		return nil, err
	}
	set := anchorsOf(string(body))
	r.anchors[rel] = set
	return set, nil
}

func miss(s site, kind, reason string) Miss {
	return Miss{Doc: s.doc, Line: s.line, Kind: kind, Cite: s.text, Reason: reason}
}

func (r *resolver) judge(s site) (Miss, bool, error) {
	if s.unclosed {
		return miss(s, KindRegionUnclosed, "the region has no END line, so the rest of the doc is not checked"), true, nil
	}
	if s.link {
		return r.judgeLink(s)
	}
	return r.judgeCite(s)
}

func (r *resolver) judgeCite(s site) (Miss, bool, error) {
	real, inside := cleanInside(repoPath(s.path))
	if !inside {
		return miss(s, KindCiteOutside, "the cite leaves the repository"), true, nil
	}
	if !r.isFile(real) {
		if !strings.Contains(s.path, "/") {
			return Miss{}, false, nil
		}
		return miss(s, KindFileMissing, "no such file"), true, nil
	}
	n, err := r.lineCount(real)
	if err != nil {
		return Miss{}, false, err
	}
	if s.from < 1 || s.to < s.from || s.to > n {
		return miss(s, KindLinePastEnd, fmt.Sprintf("%s has %d lines", s.path, n)), true, nil
	}
	return Miss{}, false, nil
}

func linkTarget(doc, target string) (string, bool) {
	rel := strings.TrimPrefix(target, "/")
	if rel == target {
		rel = path.Join(path.Dir(doc), target)
	}
	return cleanInside(rel)
}

func cleanInside(rel string) (string, bool) {
	rel = path.Clean(rel)
	return rel, rel != ".." && !strings.HasPrefix(rel, "../")
}

func (r *resolver) judgeLink(s site) (Miss, bool, error) {
	target := s.doc
	if s.path != "" {
		var inside bool
		if target, inside = linkTarget(s.doc, s.path); !inside {
			return miss(s, KindLinkMissing, "the link leaves the repository"), true, nil
		}
	}
	info, err := os.Stat(r.abs(target))
	if err != nil {
		return miss(s, KindLinkMissing, "the link target does not exist"), true, nil
	}
	if s.frag == "" || info.IsDir() || !strings.HasSuffix(target, ".md") {
		return Miss{}, false, nil
	}
	set, err := r.anchorSet(target)
	if err != nil {
		return Miss{}, false, err
	}
	if !set[strings.ToLower(decodeFragment(s.frag))] {
		return miss(s, KindAnchorMissing, fmt.Sprintf("%s has no heading with this anchor", target)), true, nil
	}
	return Miss{}, false, nil
}

func decodeFragment(frag string) string {
	if decoded, err := url.PathUnescape(frag); err == nil {
		return decoded
	}
	return frag
}
