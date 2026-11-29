package clilint

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	ruleHyphenName   = "CD-04"
	ruleSingleDash   = "CD-20"
	ruleHelpCoverage = "CD-30"
	ruleHelpGroups   = "CD-31"
	ruleSummaryLen   = "CD-35"
	ruleRefDrift     = "ref-drift"
	ruleStale        = "baseline-stale"

	summaryLimit = 80

	ReferenceRel = "docs/reference/evolve-commands.md"
)

var (
	singleDashFlag = regexp.MustCompile(`(?:^|[\s(\[|,=])-[A-Za-z]{2,}[A-Za-z0-9-]*`)
	buildHistory   = regexp.MustCompile(`(?i)phase\s*3|\bv\d+\.\d+|\bports?\b|utilities|helpers`)
	refEntry       = regexp.MustCompile("(?m)^#### `([^`\\s]+)`")
	refMapRow      = regexp.MustCompile("(?m)^\\| \\[`([^`\\s]+)`\\]")
)

type Verb struct {
	Name    string
	Summary string
}

type Input struct {
	Verbs     []Verb
	Help      string
	Reference string
	Baseline  []Entry
}

type Entry struct {
	Rule string `json:"rule"`
	Verb string `json:"verb"`
}

type Finding struct {
	Rule      string `json:"rule"`
	Verb      string `json:"verb"`
	Message   string `json:"message"`
	Fix       string `json:"fix"`
	Baselined bool   `json:"baselined"`
}

type Report struct {
	Findings []Finding `json:"findings"`
}

func (r Report) Failed() bool {
	for _, f := range r.Findings {
		if !f.Baselined {
			return true
		}
	}
	return false
}

func Lint(in Input) Report {
	var found []Finding
	found = append(found, registryFindings(in.Verbs)...)
	found = append(found, helpFindings(in.Verbs, in.Help)...)
	found = append(found, driftFindings(in.Verbs, in.Reference)...)
	found = dedupe(found)
	return applyBaseline(found, in.Baseline)
}

func registryFindings(verbs []Verb) []Finding {
	var out []Finding
	for _, v := range verbs {
		if strings.Contains(v.Name, "-") {
			out = append(out, Finding{
				Rule:    ruleHyphenName,
				Verb:    v.Name,
				Message: fmt.Sprintf("the name %q joins a noun and a verb with a hyphen", v.Name),
				Fix:     "make it a sub-verb of a group verb and keep the old name as an alias for one release",
			})
		}
		if n := utf8.RuneCountInString(v.Summary); n > summaryLimit {
			out = append(out, Finding{
				Rule:    ruleSummaryLen,
				Verb:    v.Name,
				Message: fmt.Sprintf("the summary has %d characters, the limit is %d", n, summaryLimit),
				Fix:     "shorten the summary and move the detail to the help of the verb",
			})
		}
	}
	return out
}

func helpFindings(verbs []Verb, help string) []Finding {
	var out []Finding
	listed := map[string]bool{}
	for _, raw := range strings.Split(help, "\n") {
		if raw == "" {
			continue
		}
		indented := raw[0] == ' ' || raw[0] == '\t'
		owner := "evolve"
		if indented {
			owner = strings.Fields(raw)[0]
			listed[owner] = true
		} else if heading := strings.TrimSuffix(raw, ":"); heading != raw && raw != "Usage:" && buildHistory.MatchString(heading) {
			out = append(out, Finding{
				Rule:    ruleHelpGroups,
				Verb:    heading,
				Message: fmt.Sprintf("the help group %q is named by build history", heading),
				Fix:     "name the group by the task its verbs do",
			})
		}
		if flag := singleDashFlag.FindString(raw); flag != "" {
			out = append(out, Finding{
				Rule:    ruleSingleDash,
				Verb:    owner,
				Message: fmt.Sprintf("the help line %q names the single-dash flag %q", strings.TrimSpace(raw), strings.TrimSpace(flag)),
				Fix:     "write each long flag with two hyphens",
			})
		}
	}
	for _, v := range verbs {
		if !listed[v.Name] {
			out = append(out, Finding{
				Rule:    ruleHelpCoverage,
				Verb:    v.Name,
				Message: "evolve --help does not list the verb",
				Fix:     "give the verb a help group in the registry",
			})
		}
	}
	return out
}

func driftFindings(verbs []Verb, reference string) []Finding {
	entries, rows := namesOf(refEntry, reference), namesOf(refMapRow, reference)
	known := map[string]bool{}
	var out []Finding
	for _, v := range verbs {
		known[v.Name] = true
		if !entries[v.Name] || !rows[v.Name] {
			out = append(out, Finding{
				Rule:    ruleRefDrift,
				Verb:    v.Name,
				Message: "the reference lacks the entry or the command map row of the verb",
				Fix:     "add a #### entry and a command map row for the verb to docs/reference/evolve-commands.md",
			})
		}
	}
	for _, set := range []map[string]bool{entries, rows} {
		for name := range set {
			if !known[name] {
				out = append(out, Finding{
					Rule:    ruleRefDrift,
					Verb:    name,
					Message: "the reference lists a verb that the registry does not hold",
					Fix:     "remove the entry and the command map row from docs/reference/evolve-commands.md",
				})
			}
		}
	}
	return out
}

func namesOf(re *regexp.Regexp, text string) map[string]bool {
	out := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out[m[1]] = true
	}
	return out
}

func dedupe(in []Finding) []Finding {
	seen := map[Entry]bool{}
	var out []Finding
	for _, f := range in {
		key := Entry{Rule: f.Rule, Verb: f.Verb}
		if !seen[key] {
			seen[key] = true
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Rule != out[j].Rule {
			return out[i].Rule < out[j].Rule
		}
		return out[i].Verb < out[j].Verb
	})
	return out
}

func applyBaseline(found []Finding, baseline []Entry) Report {
	allowed := map[Entry]bool{}
	for _, e := range baseline {
		allowed[e] = true
	}
	used := map[Entry]bool{}
	for i, f := range found {
		key := Entry{Rule: f.Rule, Verb: f.Verb}
		if allowed[key] {
			found[i].Baselined = true
			used[key] = true
		}
	}
	for _, e := range baseline {
		if !used[e] {
			found = append(found, Finding{
				Rule:    ruleStale,
				Verb:    e.Verb,
				Message: fmt.Sprintf("the baseline entry %s %s matches no finding", e.Rule, e.Verb),
				Fix:     "remove the entry from the baseline: the baseline only shrinks",
			})
		}
	}
	if found == nil {
		found = []Finding{}
	}
	return Report{Findings: found}
}
