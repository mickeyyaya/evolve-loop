package wavehealth

import "fmt"

const ciThreshold = "completed success is OK; completed failure is FIX-LOCAL; not completed is OK; any other reading is BRAKE"

const (
	localCIThreshold = "local floor record of the head: completed success is OK; completed failure or no record is FIX-LOCAL; any other reading is BRAKE"
	localCIVerify    = "run evolve integration verify"
	LocalNoRecord    = "no-record"
)

var pendingCIStatuses = map[string]bool{"queued": true, "in_progress": true, "waiting": true, "pending": true, "requested": true}

func ciStep(s Snapshot) Step {
	if !s.CI.Known {
		return notGathered("A6", ciThreshold)
	}
	ci := s.CI.Value
	if ci.Local {
		return localCIStep(ci)
	}
	st := Step{ID: "A6", Threshold: ciThreshold, Result: ResultOK}
	switch {
	case !ci.Available:
		st.Reading, st.Result, st.Action = "main CI unavailable", ResultFixLocal, "run evolve doctor probe gh and read the result"
	case ci.Status == "completed" && ci.Conclusion == "success":
		st.Reading = "required.yml on main: completed success"
	case ci.Status == "completed" && ci.Conclusion == "failure":
		st.Reading, st.Result = "required.yml on main: completed failure", ResultFixLocal
		st.Action = fmt.Sprintf("run evolve ci classify %s --json; exit 0 means a retry is safe", ci.RunID)
	case pendingCIStatuses[ci.Status]:
		st.Reading, st.Action = "required.yml on main: "+ci.Status, "start no integration batch"
	default:
		st.Reading = fmt.Sprintf("unmapped reading: status %q conclusion %q", ci.Status, ci.Conclusion)
		st.Result, st.Action = ResultBrake, brakeAction
	}
	return st
}

func localCIStep(ci CIState) Step {
	st := Step{ID: "A6", Threshold: localCIThreshold, Result: ResultFixLocal, Action: localCIVerify}
	switch {
	case !ci.Available:
		st.Reading = "local floor record of the head is unreadable"
	case ci.Status == LocalNoRecord:
		st.Reading = "local floor record of the head: no record"
	case ci.Status == "completed" && ci.Conclusion == "success":
		st.Reading, st.Result, st.Action = "local floor record of the head: completed success", ResultOK, ""
	case ci.Status == "completed" && ci.Conclusion == "failure":
		st.Reading = "local floor record of the head: completed failure"
		st.Action = "fix the red tiers that the record of the head names, then run evolve integration verify"
	default:
		st.Reading = fmt.Sprintf("unmapped reading: status %q conclusion %q", ci.Status, ci.Conclusion)
		st.Result, st.Action = ResultBrake, brakeAction
	}
	return st
}
