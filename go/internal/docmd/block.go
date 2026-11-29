// Package docmd is the one reader of the Markdown rules that more than one doc gate shares.
// See docs/architecture/packages/internal-docmd.md.
package docmd

import (
	"regexp"
	"strings"
)

const RegionMarker = "GENERATED:"

var headingPattern = regexp.MustCompile(`^ {0,3}#{1,6}(?:[ \t]+(.*?))?(?:[ \t]+#+)?[ \t]*$`)

func FenceOpen(trimmed string) string {
	if run := leadingRun(trimmed, "`"); run >= 3 && !strings.Contains(trimmed[run:], "`") {
		return strings.Repeat("`", run)
	}
	if run := leadingRun(trimmed, "~"); run >= 3 {
		return strings.Repeat("~", run)
	}
	return ""
}

func FenceCloses(trimmed, marker string) bool {
	return marker != "" && strings.HasPrefix(trimmed, marker) && strings.TrimLeft(trimmed, marker[:1]) == ""
}

type Fence struct{ marker string }

func (f *Fence) Skips(line string) bool {
	trimmed := strings.TrimSpace(line)
	if f.marker != "" {
		if FenceCloses(trimmed, f.marker) {
			f.marker = ""
		}
		return true
	}
	f.marker = FenceOpen(trimmed)
	return f.marker != ""
}

func RegionEdge(line string) int {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "<!--") || !strings.Contains(trimmed, RegionMarker) {
		return 0
	}
	switch {
	case strings.Contains(trimmed, " END"):
		return -1
	case strings.Contains(trimmed, " BEGIN"):
		return 1
	}
	return 0
}

func Heading(line string) (string, bool) {
	m := headingPattern.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func leadingRun(text, c string) int {
	return len(text) - len(strings.TrimLeft(text, c))
}
