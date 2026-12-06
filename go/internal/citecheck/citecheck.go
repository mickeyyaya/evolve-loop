// Package citecheck validates offline file:line citations and relative links in Markdown documents.
// See docs/architecture/packages/internal-citecheck.md.
package citecheck

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	KindLineOutOfRange = "line-out-of-range"
	KindPathAbsent     = "path-absent"
	KindLinkBroken     = "link-broken"
)

type Finding struct {
	Doc  string
	Line int
	Cite string
	Kind string
}

var (
	codeSpanRE = regexp.MustCompile("`([^`\n]+)`")
	citeSpanRE = regexp.MustCompile("^([^`\\s:]+):(\\d+(?:-\\d+)?(?:,\\d+(?:-\\d+)?)*)$")
	linkRE     = regexp.MustCompile(`\]\(([^)\s]+)`)
)

func Check(root, doc string) ([]Finding, error) {
	absDoc := doc
	if !filepath.IsAbs(doc) {
		absDoc = filepath.Join(root, filepath.FromSlash(doc))
	}
	raw, err := os.ReadFile(absDoc)
	if err != nil {
		return nil, err
	}
	relDoc := displayDoc(root, absDoc, doc)
	docDir := filepath.Dir(absDoc)
	lineCounts := map[string]int{}
	var findings []Finding
	fence := ""
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if fence == "" {
			if marker := fenceMarker(trimmed); marker != "" {
				fence = marker
				continue
			}
		} else {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		lineNum := i + 1
		for _, span := range codeSpanRE.FindAllStringSubmatch(line, -1) {
			if f, ok := checkCodeCite(root, relDoc, lineNum, span[1], lineCounts); ok {
				findings = append(findings, f)
			}
		}
		stripped := codeSpanRE.ReplaceAllString(line, "")
		for _, m := range linkRE.FindAllStringSubmatch(stripped, -1) {
			if f, ok := checkLink(docDir, relDoc, lineNum, m[1]); ok {
				findings = append(findings, f)
			}
		}
	}
	return findings, nil
}

func fenceMarker(trimmed string) string {
	if strings.HasPrefix(trimmed, "```") {
		return "```"
	}
	if strings.HasPrefix(trimmed, "~~~") {
		return "~~~"
	}
	return ""
}

func displayDoc(root, absDoc, orig string) string {
	absRoot, err1 := filepath.Abs(root)
	absFile, err2 := filepath.Abs(absDoc)
	if err1 == nil && err2 == nil {
		if rel, err := filepath.Rel(absRoot, absFile); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(orig)
}

func checkCodeCite(root, relDoc string, lineNum int, span string, lineCounts map[string]int) (Finding, bool) {
	m := citeSpanRE.FindStringSubmatch(span)
	if m == nil {
		return Finding{}, false
	}
	pathPart := m[1]
	if strings.HasPrefix(pathPart, "-") || (!strings.Contains(pathPart, "/") && !strings.Contains(pathPart, ".")) {
		return Finding{}, false
	}
	nLines, cached := lineCounts[pathPart]
	if !cached {
		body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(pathPart)))
		if err != nil {
			nLines = -1
		} else {
			nLines = countLines(body)
		}
		lineCounts[pathPart] = nLines
	}
	if nLines < 0 {
		return Finding{Doc: relDoc, Line: lineNum, Cite: span, Kind: KindPathAbsent}, true
	}
	for _, part := range strings.Split(m[2], ",") {
		startStr, endStr, hasRange := strings.Cut(part, "-")
		startLine, err1 := strconv.Atoi(startStr)
		endLine := startLine
		var err2 error
		if hasRange {
			endLine, err2 = strconv.Atoi(endStr)
		}
		if err1 != nil || err2 != nil || startLine < 1 || endLine < startLine || endLine > nLines {
			return Finding{Doc: relDoc, Line: lineNum, Cite: span, Kind: KindLineOutOfRange}, true
		}
	}
	return Finding{}, false
}

func countLines(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	n := bytes.Count(b, []byte{'\n'})
	if b[len(b)-1] != '\n' {
		n++
	}
	return n
}

func checkLink(docDir, relDoc string, lineNum int, target string) (Finding, bool) {
	if strings.HasPrefix(target, "#") || strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
		return Finding{}, false
	}
	pathPart, _, _ := strings.Cut(target, "#")
	if _, err := os.Stat(filepath.Join(docDir, filepath.FromSlash(pathPart))); err != nil {
		return Finding{Doc: relDoc, Line: lineNum, Cite: target, Kind: KindLinkBroken}, true
	}
	return Finding{}, false
}
