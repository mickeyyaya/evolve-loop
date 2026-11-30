package cliroute

import (
	"fmt"

	"github.com/mickeyyaya/evolve-loop/go/internal/llmroute"
	"github.com/mickeyyaya/evolve-loop/go/internal/profiles"
)

const capabilityUnjudgedNote = "the host does not judge capabilities, so the chain of a seat with needs is not filtered"

func (v resolver) requireNeeds(req Request, prof *profiles.Profile, rule string, plan llmroute.Plan) (llmroute.Plan, []string, error) {
	toolPlan, notes, err := v.requireToolUse(req, rule, plan)
	if err != nil {
		return plan, nil, err
	}
	needPlan, needNotes, err := v.requireCapabilities(profileNeeds(prof), rule, toolPlan)
	return needPlan, append(notes, needNotes...), err
}

func profileNeeds(prof *profiles.Profile) []string {
	if prof == nil {
		return nil
	}
	return prof.Needs
}

func dropIncapable(v resolver, res resolution) (resolution, error) {
	plan, notes, err := v.requireNeeds(res.req, res.prof, res.rule, res.plan)
	if err != nil {
		return res, err
	}
	res.plan = plan
	for _, note := range notes {
		res = res.noted("%s", note)
	}
	return res, nil
}

func (v resolver) requireCapabilities(needs []string, rule string, plan llmroute.Plan) (llmroute.Plan, []string, error) {
	if len(needs) == 0 {
		return plan, nil, nil
	}
	if v.host.Lacks == nil {
		return plan, []string{capabilityUnjudgedNote}, nil
	}
	var notes []string
	for _, need := range needs {
		kept, dropped := llmroute.DropDrivers(plan, func(driver string) bool { return v.host.Lacks(driver, need) })
		if len(dropped) > 0 && len(kept.Candidates) == 0 {
			return plan, nil, &CapabilityError{Rule: rule, Capability: need, Dropped: dropped}
		}
		if len(dropped) > 0 {
			plan = kept
			notes = append(notes, fmt.Sprintf("%v dropped: no capability %s", dropped, need))
		}
	}
	return plan, notes, nil
}
