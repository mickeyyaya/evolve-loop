package prompts

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

const SeverityWarning = "warning"

const (
	personaLineBudget  = 200
	personaMaxEmphasis = 3
)

var personaAllowedTags = []string{"example", "untrusted_data"}

var (
	emphasisRe  = regexp.MustCompile(`\b(MUST|NEVER|ALWAYS|CRITICAL|IMPORTANT|MANDATORY|FORBIDDEN|REQUIRED)\b`)
	reasoningRe = regexp.MustCompile(`"(reasoning|thinking|trace|thoughts)"\s*:`)
	scratchRe   = regexp.MustCompile(`(?i)^#{1,6}\s.*scratchpad`)
	headingRe   = regexp.MustCompile(`^#{1,6}\s`)
	closingRe   = regexp.MustCompile(`(?i)^#{1,6}\s+(before you hand off|closing checklist)\b`)
	deliverRe   = regexp.MustCompile("`[^`\\s]*(/|\\.md|\\.json)[^`\\s]*`")
	phraseRe    = regexp.MustCompile(`(?i)double[- ]check|think step[- ]by[- ]step|be thorough`)
	linkRe      = regexp.MustCompile(`\[[^\]]*\]\(([^)\s]+)[^)]*\)`)
	tagRe       = regexp.MustCompile(`</?([A-Za-z][A-Za-z0-9_-]*)(?:\s[^>]*)?>`)
	inlineRe    = regexp.MustCompile("`[^`]*`")
	commentRe   = regexp.MustCompile(`<!--.*?-->`)
)

type Finding struct {
	Persona  string
	Rule     string
	Severity string
	Line     int
	Message  string
}

func (f Finding) String() string {
	return fmt.Sprintf("persona-standard %s %s:%d: %s", f.Rule, f.Persona, f.Line, f.Message)
}

type personaLine struct {
	no     int
	raw    string
	prose  string
	fenced bool
}

type personaDoc struct {
	fsys  fs.FS
	path  string
	lines []personaLine
}

func PersonaLineBudget(personaPath string) int {
	if isReferenceFile(personaPath) {
		return 0
	}
	return personaLineBudget
}

func PersonaAllowedTags() []string {
	return append([]string(nil), personaAllowedTags...)
}

func LintPersona(fsys fs.FS, personaPath string) ([]Finding, error) {
	data, err := fs.ReadFile(fsys, personaPath)
	if err != nil {
		return nil, fmt.Errorf("lint persona: %w", err)
	}
	doc := personaDoc{fsys: fsys, path: personaPath, lines: splitPersonaLines(string(data))}
	var findings []Finding
	for _, rule := range personaRules {
		findings = append(findings, rule(doc)...)
	}
	return findings, nil
}

func LintPersonaTree(fsys fs.FS, dir string) ([]Finding, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("lint persona tree: %w", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "evolve-") && strings.HasSuffix(e.Name(), ".md") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var all []Finding
	for _, name := range names {
		found, err := LintPersona(fsys, path.Join(dir, name))
		if err != nil {
			return nil, err
		}
		all = append(all, found...)
	}
	return all, nil
}

var personaRules = []func(personaDoc) []Finding{
	lintEmphasis, lintReasoningExtraction, lintClosingChecklist, lintLineBudget,
	lintGenericPhrases, lintReferenceLinks, lintTagVocabulary,
}

func isReferenceFile(p string) bool {
	return strings.HasSuffix(path.Base(p), "-reference.md")
}

func splitPersonaLines(text string) []personaLine {
	raw := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	lines := make([]personaLine, len(raw))
	fenced := false
	for i, l := range raw {
		isFence := strings.HasPrefix(strings.TrimSpace(l), "```")
		if isFence {
			fenced = !fenced
		}
		lines[i] = personaLine{
			no:     i + 1,
			raw:    l,
			prose:  inlineRe.ReplaceAllString(commentRe.ReplaceAllString(l, ""), ""),
			fenced: fenced || isFence,
		}
	}
	return lines
}

func (d personaDoc) finding(rule string, line int, format string, args ...any) Finding {
	return Finding{Persona: d.path, Rule: rule, Severity: SeverityWarning, Line: line, Message: fmt.Sprintf(format, args...)}
}

func (d personaDoc) proseLines() []personaLine {
	var out []personaLine
	for _, l := range d.lines {
		if !l.fenced {
			out = append(out, l)
		}
	}
	return out
}

func lintEmphasis(d personaDoc) []Finding {
	count := 0
	for _, l := range d.proseLines() {
		for range emphasisRe.FindAllString(l.prose, -1) {
			count++
			if count == personaMaxEmphasis+1 {
				return []Finding{d.finding("L1", l.no, "more than %d words in capitals for emphasis", personaMaxEmphasis)}
			}
		}
	}
	return nil
}

func lintReasoningExtraction(d personaDoc) []Finding {
	var out []Finding
	for _, l := range d.lines {
		if m := reasoningRe.FindStringSubmatch(l.raw); m != nil {
			out = append(out, d.finding("L2", l.no, "JSON field %q asks for reasoning in the output", m[1]))
		} else if !l.fenced && scratchRe.MatchString(l.raw) {
			out = append(out, d.finding("L2", l.no, "heading asks for a scratchpad"))
		}
	}
	return out
}

func lintClosingChecklist(d personaDoc) []Finding {
	if isReferenceFile(d.path) {
		return nil
	}
	last := -1
	prose := d.proseLines()
	for i, l := range prose {
		if headingRe.MatchString(l.raw) {
			last = i
		}
	}
	if last < 0 {
		return []Finding{d.finding("L3", 1, "no heading: the last heading must be the closing checklist")}
	}
	heading := prose[last]
	if !closingRe.MatchString(heading.raw) {
		return []Finding{d.finding("L3", heading.no, "the last heading is not the closing checklist")}
	}
	for _, l := range d.lines[heading.no:] {
		if deliverRe.MatchString(l.raw) {
			return nil
		}
	}
	return []Finding{d.finding("L3", heading.no, "the closing checklist names no deliverable path")}
}

func lintLineBudget(d personaDoc) []Finding {
	budget := PersonaLineBudget(d.path)
	if budget == 0 || len(d.lines) <= budget {
		return nil
	}
	return []Finding{d.finding("L4", budget+1, "%d lines, the budget is %d", len(d.lines), budget)}
}

func lintGenericPhrases(d personaDoc) []Finding {
	var out []Finding
	for _, l := range d.proseLines() {
		if m := phraseRe.FindString(l.prose); m != "" {
			out = append(out, d.finding("L5", l.no, "generic phrase %q: name the check or the stop criterion instead", m))
		}
	}
	return out
}

func localLinks(lines []personaLine) []personaLine {
	var out []personaLine
	for _, l := range lines {
		if l.fenced {
			continue
		}
		for _, m := range linkRe.FindAllStringSubmatch(l.prose, -1) {
			if target := localTarget(m[1]); target != "" {
				out = append(out, personaLine{no: l.no, raw: target})
			}
		}
	}
	return out
}

func localTarget(href string) string {
	if strings.Contains(href, "://") || strings.HasPrefix(href, "mailto:") {
		return ""
	}
	target, _, _ := strings.Cut(href, "#")
	return target
}

func lintReferenceLinks(d personaDoc) []Finding {
	var out []Finding
	for _, link := range localLinks(d.lines) {
		resolved := path.Join(path.Dir(d.path), link.raw)
		if _, err := fs.Stat(d.fsys, resolved); err != nil {
			out = append(out, d.finding("L6", link.no, "link target %s does not resolve", link.raw))
			continue
		}
		if !isReferenceFile(resolved) {
			continue
		}
		data, err := fs.ReadFile(d.fsys, resolved)
		if err != nil {
			continue
		}
		if len(localLinks(splitPersonaLines(string(data)))) > 0 {
			out = append(out, d.finding("L6", link.no, "reference file %s links onward: keep each link one level deep", link.raw))
		}
	}
	return out
}

func lintTagVocabulary(d personaDoc) []Finding {
	var out []Finding
	seen := map[string]bool{}
	for _, l := range d.proseLines() {
		for _, m := range tagRe.FindAllStringSubmatch(l.prose, -1) {
			name := m[1]
			if seen[name] || isAllowedTag(name) {
				continue
			}
			seen[name] = true
			out = append(out, d.finding("L7", l.no, "tag <%s> is not in the allowed list %v", name, personaAllowedTags))
		}
	}
	return out
}

func isAllowedTag(name string) bool {
	for _, t := range personaAllowedTags {
		if t == name {
			return true
		}
	}
	return false
}
