package incidentkb

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type retroAction struct {
	ID         string
	Cause      string
	Tier       string
	PR         int
	Guard      string
	Expires    string
	PairedWith string
}

func checkRetroActions(raw []byte, res Resolver) []string {
	m, _, err := parseFrontmatterMap(raw)
	if err != nil {
		return nil
	}
	status, _ := m["status"].(string)
	if !retroActionsRequired(status) {
		return nil
	}
	var causes []RetroCause
	if v, ok := m["causes"]; ok {
		causes, err = decodeRetroCauses(v)
		if err != nil {
			return nil
		}
	}
	actions, err := decodeRetroActions(m["actions"])
	if err != nil {
		return []string{err.Error()}
	}
	return validateRetroActions(causes, actions, res)
}

func retroActionsRequired(status string) bool {
	idx := slices.Index(RetroStates, status)
	return idx >= slices.Index(RetroStates, "actions-filed")
}

func decodeRetroActions(v any) ([]retroAction, error) {
	if v == nil {
		return nil, nil
	}
	if s, ok := v.(string); ok && s == "" {
		return nil, nil
	}
	seq, err := asSeq("actions", v)
	if err != nil {
		return nil, err
	}
	out := make([]retroAction, 0, len(seq))
	for _, it := range seq {
		a, err := decodeRetroAction(it)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func decodeRetroAction(v any) (retroAction, error) {
	m, err := asMap("actions", v)
	if err != nil {
		return retroAction{}, err
	}
	var a retroAction
	for k, fv := range m {
		switch k {
		case "id":
			a.ID, err = asString("actions.id", fv)
		case "cause":
			a.Cause, err = asString("actions.cause", fv)
		case "tier":
			a.Tier, err = asString("actions.tier", fv)
		case "pr":
			a.PR, err = asInt("actions.pr", fv)
		case "guard":
			a.Guard, err = asString("actions.guard", fv)
		case "expires":
			a.Expires, err = asString("actions.expires", fv)
		case "paired_with":
			a.PairedWith, err = asString("actions.paired_with", fv)
		}
		if err != nil {
			return retroAction{}, err
		}
	}
	return a, nil
}

func isStrongTier(tier string) bool {
	return tier == "eliminate" || tier == "substitute" || tier == "engineer"
}

func isWeakTier(tier string) bool {
	return tier == "administrative" || tier == "weakest"
}

func validateRetroActions(causes []RetroCause, actions []retroAction, res Resolver) []string {
	var problems []string
	strongIDs := map[string]bool{}
	strongByCause := map[string]bool{}
	for _, a := range actions {
		if isStrongTier(a.Tier) {
			if strings.TrimSpace(a.ID) != "" {
				strongIDs[a.ID] = true
			}
			if strings.TrimSpace(a.Cause) != "" {
				strongByCause[a.Cause] = true
			}
		}
	}
	for _, a := range actions {
		switch {
		case isStrongTier(a.Tier):
			guard := strings.TrimSpace(a.Guard)
			if guard == "" {
				problems = append(problems, fmt.Sprintf("%s: action %s at tier %s requires a guard", CodeNoGuard, a.ID, a.Tier))
			} else if m := testNameRE.FindStringSubmatch(guard); m != nil {
				problems = append(problems, resolveStrings([]string{m[1] + m[3]}, CodeUnknownTest, res.Test)...)
			}
		case isWeakTier(a.Tier):
			if _, err := time.Parse("2006-01-02", strings.TrimSpace(a.Expires)); err != nil {
				problems = append(problems, fmt.Sprintf("%s: action %s at tier %s requires a valid expires date", CodeUnboundedWeakAction, a.ID, a.Tier))
			}
			pair := strings.TrimSpace(a.PairedWith)
			if pair == "" || pair == a.ID || !strongIDs[pair] {
				problems = append(problems, fmt.Sprintf("%s: action %s at tier %s requires paired_with naming a stronger action", CodeUnboundedWeakAction, a.ID, a.Tier))
			}
		default:
			problems = append(problems, fmt.Sprintf("action %s has unknown tier %q", a.ID, a.Tier))
		}
	}
	for _, c := range causes {
		if c.Status == CauseRefuted {
			continue
		}
		if !strongByCause[c.ID] {
			problems = append(problems, fmt.Sprintf("%s: cause %s has no action at engineer tier or stronger", CodeWeakCause, c.ID))
		}
	}
	return problems
}
