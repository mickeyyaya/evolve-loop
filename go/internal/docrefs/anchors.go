package docrefs

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/mickeyyaya/evolve-loop/go/internal/docmd"
)

var (
	mdLinkPattern = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	tagPattern    = regexp.MustCompile(`<[^>]*>`)
	idPattern     = regexp.MustCompile(`(?:id|name)=["']([^"']+)["']`)
)

func anchorsOf(body string) map[string]bool {
	set := map[string]bool{}
	seen := map[string]int{}
	var fence docmd.Fence
	for _, line := range strings.Split(body, "\n") {
		if fence.Skips(line) {
			continue
		}
		text, ok := docmd.Heading(line)
		if !ok {
			continue
		}
		slug := slugOf(text)
		n := seen[slug]
		seen[slug]++
		if n > 0 {
			slug += "-" + strconv.Itoa(n)
		}
		set[slug] = true
	}
	for _, m := range idPattern.FindAllStringSubmatch(body, -1) {
		set[strings.ToLower(m[1])] = true
	}
	return set
}

func slugOf(text string) string {
	text = mdLinkPattern.ReplaceAllString(text, "$1")
	text = tagPattern.ReplaceAllString(text, "")
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}
