package incidentkb

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	CauseHypothesis   = "hypothesis"
	CauseInconclusive = "inconclusive"
	CauseConfirmed    = "confirmed"
	CauseRefuted      = "refuted"

	ProofRedFirst        = "red-first"
	ProofControlledRerun = "controlled-rerun"
)

var validCauseStatuses = []string{CauseHypothesis, CauseInconclusive, CauseConfirmed, CauseRefuted}

type RetroRuledOut struct {
	Alt string
	Ev  string
}

type RetroProofRun struct {
	Tree      string
	Cmd       string
	Exit      int
	OutSHA256 string
	Ev        string
}

type RetroProof struct {
	Kind   string
	Factor string
	Runs   []RetroProofRun
}

type RetroCause struct {
	ID            string
	Class         string
	Claim         string
	Status        string
	DecidingStep  string
	ExecutingStep string
	RuledOut      []RetroRuledOut
	Proof         RetroProof
}

func decodeRetroCauses(v any) ([]RetroCause, error) {
	if s, ok := v.(string); ok && s == "" {
		return nil, nil
	}
	seq, err := asSeq("causes", v)
	if err != nil {
		return nil, err
	}
	out := make([]RetroCause, 0, len(seq))
	for _, it := range seq {
		c, err := decodeRetroCause(it)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func decodeRetroCause(v any) (RetroCause, error) {
	m, err := asMap("causes", v)
	if err != nil {
		return RetroCause{}, err
	}
	var c RetroCause
	for k, fv := range m {
		switch k {
		case "id":
			c.ID, err = asString("causes.id", fv)
		case "class":
			c.Class, err = asString("causes.class", fv)
		case "claim":
			c.Claim, err = asString("causes.claim", fv)
		case "status":
			c.Status, err = asString("causes.status", fv)
		case "deciding_step":
			c.DecidingStep, err = asString("causes.deciding_step", fv)
		case "executing_step":
			c.ExecutingStep, err = asString("causes.executing_step", fv)
		case "ruled_out":
			c.RuledOut, err = decodeRetroRuledOut(fv)
		case "proof":
			c.Proof, err = decodeRetroProof(fv)
		}
		if err != nil {
			return RetroCause{}, err
		}
	}
	return c, nil
}

func decodeRetroRuledOut(v any) ([]RetroRuledOut, error) {
	if s, ok := v.(string); ok && s == "" {
		return nil, nil
	}
	seq, err := asSeq("causes.ruled_out", v)
	if err != nil {
		return nil, err
	}
	out := make([]RetroRuledOut, 0, len(seq))
	for _, it := range seq {
		f, err := stringFields("causes.ruled_out", it)
		if err != nil {
			return nil, err
		}
		out = append(out, RetroRuledOut{Alt: f["alt"], Ev: f["ev"]})
	}
	return out, nil
}

func decodeRetroProof(v any) (RetroProof, error) {
	if s, ok := v.(string); ok && s == "" {
		return RetroProof{}, nil
	}
	m, err := asMap("causes.proof", v)
	if err != nil {
		return RetroProof{}, err
	}
	var p RetroProof
	for k, fv := range m {
		switch k {
		case "kind":
			p.Kind, err = asString("causes.proof.kind", fv)
		case "factor":
			p.Factor, err = asString("causes.proof.factor", fv)
		case "runs":
			p.Runs, err = decodeRetroProofRuns(fv)
		}
		if err != nil {
			return RetroProof{}, err
		}
	}
	return p, nil
}

func decodeRetroProofRuns(v any) ([]RetroProofRun, error) {
	seq, err := asSeq("causes.proof.runs", v)
	if err != nil {
		return nil, err
	}
	out := make([]RetroProofRun, 0, len(seq))
	for _, it := range seq {
		m, err := asMap("causes.proof.runs", it)
		if err != nil {
			return nil, err
		}
		var r RetroProofRun
		for k, fv := range m {
			switch k {
			case "tree":
				r.Tree, err = asString("causes.proof.runs.tree", fv)
			case "cmd":
				r.Cmd, err = asString("causes.proof.runs.cmd", fv)
			case "exit":
				r.Exit, err = asInt("causes.proof.runs.exit", fv)
			case "out_sha256":
				r.OutSHA256, err = asString("causes.proof.runs.out_sha256", fv)
			case "ev":
				r.Ev, err = asString("causes.proof.runs.ev", fv)
			}
			if err != nil {
				return nil, err
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func validateRetroCauses(causes []RetroCause) []string {
	var problems []string
	for _, c := range causes {
		label := c.ID
		if strings.TrimSpace(label) == "" {
			label = "(missing id)"
			problems = append(problems, "cause missing id")
		}
		if !slices.Contains(validCauseStatuses, c.Status) {
			problems = append(problems, fmt.Sprintf("cause %s has invalid status %q", label, c.Status))
		}
		if len(c.RuledOut) == 0 {
			problems = append(problems, fmt.Sprintf("cause %s has no ruled_out alternative", label))
		}
		for _, ro := range c.RuledOut {
			if strings.TrimSpace(ro.Alt) == "" || strings.TrimSpace(ro.Ev) == "" {
				problems = append(problems, fmt.Sprintf("cause %s has incomplete ruled_out entry", label))
			}
		}
		if c.Status == CauseConfirmed {
			problems = append(problems, validateConfirmedProof(label, c.Proof)...)
		}
	}
	return problems
}

func validateConfirmedProof(label string, p RetroProof) []string {
	if p.Kind == "" || len(p.Runs) == 0 {
		return []string{fmt.Sprintf("cause %s is confirmed with no proof", label)}
	}
	var problems []string
	for i, run := range p.Runs {
		if strings.TrimSpace(run.Tree) == "" || strings.TrimSpace(run.Cmd) == "" || !isHex64(run.OutSHA256) || strings.TrimSpace(run.Ev) == "" {
			problems = append(problems, fmt.Sprintf("cause %s proof run %d lacks tree, cmd, out_sha256, or ev", label, i+1))
		}
	}
	switch p.Kind {
	case ProofRedFirst:
		if len(p.Runs) != 3 {
			problems = append(problems, fmt.Sprintf("cause %s red-first proof needs 3 runs, got %d", label, len(p.Runs)))
			return problems
		}
		if p.Runs[0].Exit == 0 || p.Runs[1].Exit != 0 || p.Runs[2].Exit == 0 {
			problems = append(problems, fmt.Sprintf("cause %s red-first proof runs must be red, green, red (got exits %d, %d, %d)", label, p.Runs[0].Exit, p.Runs[1].Exit, p.Runs[2].Exit))
		}
	case ProofControlledRerun:
		if strings.TrimSpace(p.Factor) == "" {
			problems = append(problems, fmt.Sprintf("cause %s controlled-rerun proof requires factor", label))
		}
		if len(p.Runs) < 2 {
			problems = append(problems, fmt.Sprintf("cause %s controlled-rerun proof needs at least 2 runs, got %d", label, len(p.Runs)))
			return problems
		}
		if p.Runs[0].Exit == 0 || p.Runs[1].Exit != 0 {
			problems = append(problems, fmt.Sprintf("cause %s controlled-rerun proof must fail at baseline and pass with factor changed", label))
		}
	default:
		problems = append(problems, fmt.Sprintf("cause %s has invalid proof kind %q", label, p.Kind))
	}
	return problems
}

func isHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func UpdateRetroCauseProof(doc []byte, causeID, status string, proof RetroProof) ([]byte, error) {
	if !slices.Contains(validCauseStatuses, status) {
		return nil, fmt.Errorf("invalid cause status %q", status)
	}
	retro, err := ParseRetro(doc)
	if err != nil {
		return nil, err
	}
	found := false
	for _, c := range retro.Causes {
		if c.ID == causeID {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("cause %q not found", causeID)
	}
	front, body, _, _ := splitFrontmatter(doc)
	lines := strings.Split(front, "\n")
	cStart, cEnd := findCausesSpan(lines)
	updated := rewriteCauseInSpan(lines[cStart:cEnd], causeID, status, proof)
	outLines := make([]string, 0, len(lines)-cEnd+cStart+len(updated))
	outLines = append(outLines, lines[:cStart]...)
	outLines = append(outLines, updated...)
	outLines = append(outLines, lines[cEnd:]...)
	return []byte("---\n" + strings.Join(outLines, "\n") + "\n---\n" + body), nil
}

func findCausesSpan(lines []string) (int, int) {
	start := -1
	for i, ln := range lines {
		trimmed := strings.TrimSpace(ln)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(ln) - len(strings.TrimLeft(ln, " "))
		if start < 0 {
			if indent == 0 {
				if k, _, ok := splitKeyValue(trimmed); ok && k == "causes" {
					start = i + 1
				}
			}
			continue
		}
		if indent == 0 {
			return start, i
		}
	}
	return start, len(lines)
}

func rewriteCauseInSpan(span []string, causeID, status string, proof RetroProof) []string {
	itemIndent := -1
	var itemStarts []int
	for i, ln := range span {
		trimmed := strings.TrimSpace(ln)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(ln) - len(strings.TrimLeft(ln, " "))
		if itemIndent < 0 {
			itemIndent = indent
		}
		if indent == itemIndent && strings.HasPrefix(trimmed, "-") {
			itemStarts = append(itemStarts, i)
		}
	}
	match := len(itemStarts) - 1
	for idx, s := range itemStarts[:len(itemStarts)-1] {
		if causeItemID(span[s:itemStarts[idx+1]]) == causeID {
			match = idx
			break
		}
	}
	s := itemStarts[match]
	e := len(span)
	if match+1 < len(itemStarts) {
		e = itemStarts[match+1]
	}
	rewritten := rewriteSingleCauseItem(span[s:e], strings.Repeat(" ", itemIndent), status, proof)
	out := make([]string, 0, len(span)-(e-s)+len(rewritten))
	out = append(out, span[:s]...)
	out = append(out, rewritten...)
	out = append(out, span[e:]...)
	return out
}

func causeItemID(item []string) string {
	tokens := tokenizeYAML(strings.Join(item, "\n"))
	seq, _ := parseYAMLSeq(tokens)
	m, _ := seq[0].(map[string]any)
	id, _ := m["id"].(string)
	return id
}

func rewriteSingleCauseItem(item []string, baseIndent, status string, proof RetroProof) []string {
	fieldIndent := baseIndent + "  "
	for _, ln := range item[1:] {
		trimmed := strings.TrimSpace(ln)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		fieldIndent = strings.Repeat(" ", len(ln)-len(strings.TrimLeft(ln, " ")))
		break
	}
	out := make([]string, 0, len(item)+len(proof.Runs)+4)
	out = append(out, item[0])
	wroteStatus := false
	skipProofIndent := -1
	for _, ln := range item[1:] {
		trimmed := strings.TrimSpace(ln)
		indent := len(ln) - len(strings.TrimLeft(ln, " "))
		if skipProofIndent >= 0 {
			if trimmed == "" || indent > skipProofIndent {
				continue
			}
			skipProofIndent = -1
		}
		if indent == len(fieldIndent) {
			if k, _, ok := splitKeyValue(trimmed); ok {
				if k == "status" {
					out = append(out, fieldIndent+"status: "+status)
					wroteStatus = true
					continue
				}
				if k == "proof" {
					skipProofIndent = indent
					continue
				}
			}
		}
		out = append(out, ln)
	}
	if !wroteStatus {
		out = append(out, fieldIndent+"status: "+status)
	}
	out = append(out, formatProofBlock(fieldIndent, proof)...)
	return out
}

func formatProofBlock(fieldIndent string, proof RetroProof) []string {
	lines := []string{
		fieldIndent + "proof:",
		fieldIndent + "  kind: " + proof.Kind,
	}
	if proof.Factor != "" {
		lines = append(lines, fieldIndent+"  factor: "+strconv.Quote(proof.Factor))
	}
	lines = append(lines, fieldIndent+"  runs:")
	for _, r := range proof.Runs {
		lines = append(lines, fmt.Sprintf("%s    - {tree: %s, cmd: %s, exit: %d, out_sha256: %s, ev: %s}",
			fieldIndent, r.Tree, strconv.Quote(r.Cmd), r.Exit, r.OutSHA256, r.Ev))
	}
	return lines
}
