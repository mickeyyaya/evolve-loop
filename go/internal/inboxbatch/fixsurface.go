package inboxbatch

import (
	"path"
	"slices"
	"strings"
)

func (it Item) FixText() string { return stampText(it.Fix) }

func (it Item) FixSurface() []string {
	var out []string
	seen := map[string]bool{}
	for _, text := range append([]string{it.FixText()}, it.Acceptance...) {
		for _, tok := range pathInProseRE.FindAllString(text, -1) {
			tok = strings.TrimRight(tok, ".")
			if !seen[tok] {
				seen[tok] = true
				out = append(out, tok)
			}
		}
	}
	return out
}

func (it Item) ProtectedReach(isProtected func(string) bool, extra []string) string {
	return FirstProtected(slices.Concat(it.mentions, it.FixSurface(), extra), isProtected)
}

func FirstProtected(paths []string, isProtected func(string) bool) string {
	if isProtected == nil {
		return ""
	}
	for _, p := range paths {
		if isProtected(p) {
			return p
		}
	}
	return ""
}

func StaleFixPaths(surface []string, exists func(string) bool) []string {
	var stale []string
	for _, tok := range surface {
		if absentAtHead(tok, exists) {
			stale = append(stale, tok)
		}
	}
	return stale
}

func absentAtHead(tok string, exists func(string) bool) bool {
	bare := strings.TrimSuffix(tok, "/")
	if !exists(strings.SplitN(bare, "/", 2)[0]) {
		return false
	}
	if isFileSpelling(bare) {
		return !exists(path.Dir(bare))
	}
	return !exists(bare)
}
