package incidentkb

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	evCiteRE   = regexp.MustCompile(`ev:(?:([0-9]{4}-[0-9]{2}-[0-9]{2}-[a-z0-9][a-z0-9-]*)/)?([A-Za-z0-9][A-Za-z0-9_-]*)(?::[0-9]+(?:-[0-9]+)?)?`)
	codeSpanRE = regexp.MustCompile("`([^`\n]+)`")
	testNameRE = regexp.MustCompile(`^(Test[A-Z0-9_][A-Za-z0-9_]*)(/\S*)?(\*?)$`)
	hhmmRE     = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	hhmmssRE   = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d:[0-5]\d$`)
)

func checkRecordWith(root, id string, raw []byte, r Resolver) []string {
	if isRetroDoc(raw) {
		return append(CheckRetroBytes(id, raw), checkRetroActions(raw, r)...)
	}
	rec, err := Parse(raw)
	if err != nil {
		return []string{err.Error()}
	}
	if rec.Schema == SchemaV2 {
		return CheckV2(root, id, raw, r)
	}
	problems := CheckBytes(id, raw)
	if rec.Schema == Schema {
		if m := datedPrefixRE.FindStringSubmatch(id); len(m) == 2 && m[1] >= CitationCutoff {
			problems = append(problems, fmt.Sprintf("%s: record dated %s must use %s", CodeSchema2Required, m[1], SchemaV2))
		}
	}
	return problems
}

func CheckV2(root, id string, raw []byte, r Resolver) []string {
	rec, err := Parse(raw)
	if err != nil {
		return []string{err.Error()}
	}
	if rec.Schema != SchemaV2 {
		return []string{fmt.Sprintf("invalid schema %q, want %q", rec.Schema, SchemaV2)}
	}
	problems := CheckBytes(id, raw)
	if rec.Status == "fixed" && len(rec.Actions) == 0 {
		problems = append(problems, fmt.Sprintf("%s: fixed record requires at least one action", CodeNoAction))
	}
	scan := scanBody(rec.Body)
	problems = append(problems, checkBundleCitations(root, id, scan.evCites)...)
	problems = append(problems, scan.problems...)
	problems = append(problems, checkResolvers(root, id, rec, scan.testNames, r)...)
	return problems
}

type bodyScan struct {
	evCites   [][]string
	testNames []string
	problems  []string
}

func scanBody(body string) bodyScan {
	var out bodyScan
	seenCite := map[string]bool{}
	seenTest := map[string]bool{}
	section, fence, inTable, lastNonBlank := "", "", false, ""
	for i, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence, lastNonBlank = "", ""
			}
			continue
		}
		if marker := fenceMarker(trimmed); marker != "" {
			if section == "Key logs" && !evCiteRE.MatchString(lastNonBlank) {
				out.problems = append(out.problems, fmt.Sprintf("%s: key log block at line %d has no ev: citation above it", CodeUncitedLog, i+1))
			}
			fence = marker
			continue
		}
		if strings.HasPrefix(line, "## ") {
			section, inTable, lastNonBlank = strings.TrimSpace(line[3:]), false, ""
			continue
		}
		if section == "Key logs" && trimmed != "" {
			lastNonBlank = line
		}
		collectLineRefs(line, seenCite, seenTest, &out)
		if section == "Timeline" {
			out.problems = append(out.problems, checkTimelineLine(trimmed, &inTable)...)
		}
	}
	return out
}

func collectLineRefs(line string, seenCite, seenTest map[string]bool, out *bodyScan) {
	for _, m := range evCiteRE.FindAllStringSubmatch(line, -1) {
		if !seenCite[m[0]] {
			seenCite[m[0]] = true
			out.evCites = append(out.evCites, m)
		}
	}
	for _, span := range codeSpanRE.FindAllStringSubmatch(line, -1) {
		if m := testNameRE.FindStringSubmatch(span[1]); m != nil {
			name := m[1] + m[3]
			if !seenTest[name] {
				seenTest[name] = true
				out.testNames = append(out.testNames, name)
			}
		}
	}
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

func checkTimelineLine(trimmed string, inTable *bool) []string {
	if !strings.HasPrefix(trimmed, "|") {
		*inTable = false
		return nil
	}
	if isTableSeparator(trimmed) {
		*inTable = true
		return nil
	}
	if !*inTable {
		return nil
	}
	var problems []string
	cells := strings.Split(strings.Trim(trimmed, "|"), "|")
	first := strings.TrimSpace(cells[0])
	if !isExactUTCTime(first) {
		problems = append(problems, fmt.Sprintf("%s: timeline row has inexact time %q", CodeInexactTime, first))
	}
	if !evCiteRE.MatchString(trimmed) {
		problems = append(problems, fmt.Sprintf("%s: timeline row %q has no ev: citation", CodeUncitedRow, trimmed))
	}
	return problems
}

func isTableSeparator(trimmed string) bool {
	cells := strings.Split(strings.Trim(trimmed, "|"), "|")
	for _, c := range cells {
		c = strings.TrimSpace(c)
		if c == "" || strings.Trim(c, "-:") != "" || !strings.Contains(c, "-") {
			return false
		}
	}
	return len(cells) > 0
}

func isExactUTCTime(s string) bool {
	if hhmmRE.MatchString(s) || hhmmssRE.MatchString(s) {
		return true
	}
	if strings.HasSuffix(s, "Z") {
		_, err := time.Parse(time.RFC3339Nano, s)
		return err == nil
	}
	return false
}

func checkBundleCitations(root, id string, cites [][]string) []string {
	var problems []string
	bundles := map[string]map[string]bool{}
	ownEntries, ok := loadBundleEntries(root, id)
	if !ok {
		problems = append(problems, fmt.Sprintf("%s: missing bundle manifest for %s", CodeNoBundle, id))
	}
	bundles[id] = ownEntries
	for _, m := range cites {
		bundleID := m[1]
		if bundleID == "" {
			bundleID = id
		}
		entries, cached := bundles[bundleID]
		if !cached {
			entries, _ = loadBundleEntries(root, bundleID)
			bundles[bundleID] = entries
		}
		if !entries[m[2]] {
			problems = append(problems, fmt.Sprintf("%s: %s", CodeAbsentEntry, m[0]))
		}
	}
	return problems
}

type bundleManifest struct {
	Entries []bundleEntry `json:"entries"`
}

type bundleEntry struct {
	ID string `json:"id"`
}

func loadBundleEntries(root, id string) (map[string]bool, bool) {
	path := filepath.Join(root, "knowledge-base", "incidents", id, "manifest.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var m bundleManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, false
	}
	entries := make(map[string]bool, len(m.Entries))
	for _, e := range m.Entries {
		entries[e.ID] = true
	}
	return entries, true
}

func checkResolvers(root, id string, rec Record, testNames []string, r Resolver) []string {
	var problems []string
	commits := append([]string(nil), rec.Commits...)
	for _, a := range rec.Actions {
		commits = append(commits, a.Commit)
	}
	problems = append(problems, resolveStrings(commits, CodeUnknownCommit, r.Commit)...)

	items := append([]string(nil), rec.Items...)
	for _, a := range rec.Actions {
		items = append(items, a.Item)
	}
	problems = append(problems, resolveStrings(items, CodeUnknownItem, r.Item)...)

	prs := append([]int(nil), rec.PRs...)
	for _, a := range rec.Actions {
		prs = append(prs, a.PR)
	}
	problems = append(problems, resolvePRs(prs, r.PR)...)

	problems = append(problems, resolveStrings(testNames, CodeUnknownTest, r.Test)...)
	if len(testNames) > 0 {
		idxPath := filepath.Join(Dir(root), "REGRESSION-COVERAGE-INDEX.md")
		raw, err := os.ReadFile(idxPath)
		if err != nil || !strings.Contains(string(raw), id+".md") {
			problems = append(problems, fmt.Sprintf("%s: %s names test(s) without a row in %s/REGRESSION-COVERAGE-INDEX.md", CodeNoIndexRow, id, RelDir))
		}
	}
	return problems
}

func resolveStrings(vals []string, code string, fn func(string) bool) []string {
	if fn == nil {
		return nil
	}
	var problems []string
	seen := map[string]bool{}
	for _, raw := range vals {
		v := strings.TrimSpace(raw)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		if !fn(v) {
			problems = append(problems, fmt.Sprintf("%s: %s", code, v))
		}
	}
	return problems
}

func resolvePRs(vals []int, fn func(int) bool) []string {
	if fn == nil {
		return nil
	}
	var problems []string
	seen := map[int]bool{}
	for _, p := range vals {
		if p <= 0 || seen[p] {
			continue
		}
		seen[p] = true
		if !fn(p) {
			problems = append(problems, fmt.Sprintf("%s: #%d", CodeUnknownPR, p))
		}
	}
	return problems
}
