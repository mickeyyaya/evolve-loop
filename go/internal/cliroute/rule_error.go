package cliroute

import "fmt"

type RuleErrorKind string

const (
	RuleLeak  RuleErrorKind = "leak"
	RuleEmpty RuleErrorKind = "empty"
)

type RuleError struct {
	Rule    string
	Kind    RuleErrorKind
	Dropped []string
	Allowed []string
}

func (e *RuleError) Error() string {
	if e.Kind == RuleLeak {
		return fmt.Sprintf("%s lists %v outside the allowed set %v", e.Rule, e.Dropped, e.Allowed)
	}
	return fmt.Sprintf("rule %s leaves no allowed CLI: %v dropped, allowed %v", e.Rule, e.Dropped, e.Allowed)
}

type CeilingError struct {
	Rule    string
	Tiers   []string
	Chain   []string
	Ceiling map[string][]string
}

func (e *CeilingError) Error() string {
	return fmt.Sprintf("rule %s: the tier ceiling leaves no CLI of %v at tiers %v (ceiling %v)", e.Rule, e.Chain, e.Tiers, e.Ceiling)
}

type ToolUseError struct {
	Rule    string
	Dropped []string
}

func (e *ToolUseError) Error() string {
	return fmt.Sprintf("rule %s leaves no CLI with tool use for a worktree phase: %v dropped", e.Rule, e.Dropped)
}

type CapabilityError struct {
	Rule       string
	Capability string
	Dropped    []string
}

func (e *CapabilityError) Error() string {
	return fmt.Sprintf("rule %s leaves no CLI with the capability %s that the seat needs: %v dropped", e.Rule, e.Capability, e.Dropped)
}

type DeliverableError struct {
	Rule    string
	Dropped []string
	Hosts   []string
}

func (e *DeliverableError) Error() string {
	return fmt.Sprintf("rule %s leaves no CLI that delivers a report: %v dropped, because a cloud seat delivers a pull request on a host of %v", e.Rule, e.Dropped, e.Hosts)
}
