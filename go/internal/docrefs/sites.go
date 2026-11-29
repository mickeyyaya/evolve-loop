package docrefs

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/docmd"
)

const unclosedRegionText = "GENERATED BEGIN without END"

type site struct {
	doc      string
	line     int
	text     string
	path     string
	from, to int
	frag     string
	link     bool
	unclosed bool
}

var (
	topDirs     = []string{"go", "docs", "skills", "agents", "guidance", ".github", "scripts"}
	moduleDirs  = []string{"internal", "cmd", "pkg", "acs"}
	citePattern = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./@+-])((?:(?:` + dirAlternation(topDirs, moduleDirs) + `)/[A-Za-z0-9_./@+-]*|[A-Za-z0-9_-][A-Za-z0-9_.-]*)\.[A-Za-z0-9]+):([0-9]+)(?:-([0-9]+))?`)
	linkPattern = regexp.MustCompile(`\]\(([^()\s]+)(?:\s+"[^"]*")?\)`)
	spanPattern = regexp.MustCompile("`[^`\n]*`")
	schemeStart = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
)

func dirAlternation(groups ...[]string) string {
	var names []string
	for _, g := range groups {
		for _, n := range g {
			names = append(names, regexp.QuoteMeta(n))
		}
	}
	return strings.Join(names, "|")
}

func sitesIn(doc, body string) []site {
	var out []site
	var fence docmd.Fence
	regionStart := 0
	for i, line := range strings.Split(body, "\n") {
		if fence.Skips(line) {
			continue
		}
		if edge := docmd.RegionEdge(line); edge != 0 {
			regionStart = 0
			if edge > 0 {
				regionStart = i + 1
			}
			continue
		}
		if regionStart > 0 {
			continue
		}
		out = append(out, citesOf(doc, i+1, line)...)
		out = append(out, linksOf(doc, i+1, line)...)
	}
	if regionStart > 0 {
		out = append(out, site{doc: doc, line: regionStart, text: unclosedRegionText, unclosed: true})
	}
	return out
}

func citesOf(doc string, n int, line string) []site {
	var out []site
	for _, m := range citePattern.FindAllStringSubmatchIndex(line, -1) {
		end := m[1]
		if end < len(line) && isWordByte(line[end]) {
			continue
		}
		from, _ := strconv.Atoi(line[m[4]:m[5]])
		to := from
		if m[6] >= 0 {
			to, _ = strconv.Atoi(line[m[6]:m[7]])
		}
		path := line[m[2]:m[3]]
		out = append(out, site{doc: doc, line: n, text: path + line[m[3]:end], path: path, from: from, to: to})
	}
	return out
}

func isWordByte(b byte) bool {
	return b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func linksOf(doc string, n int, line string) []site {
	blanked := spanPattern.ReplaceAllStringFunc(line, func(s string) string { return strings.Repeat(" ", len(s)) })
	var out []site
	for _, m := range linkPattern.FindAllStringSubmatch(blanked, -1) {
		target := m[1]
		if !isLocal(target) {
			continue
		}
		path, frag, _ := strings.Cut(target, "#")
		if decoded, err := url.PathUnescape(path); err == nil {
			path = decoded
		}
		out = append(out, site{doc: doc, line: n, text: target, path: path, frag: frag, link: true})
	}
	return out
}

func isLocal(target string) bool {
	return !schemeStart.MatchString(target) && !strings.HasPrefix(target, "//") && !strings.ContainsAny(target, "<>{}$*|")
}
