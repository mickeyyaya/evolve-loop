package inboxbatch

import (
	"maps"
	"slices"
)

type FieldOwner string

const (
	AuthorOwned        FieldOwner = "author"
	CuratorOwned       FieldOwner = "curator"
	LoopStampOwned     FieldOwner = "loop-stamp"
	OperatorStampOwned FieldOwner = "operator-stamp"
)

type ValueShape string

const (
	TextValue    ValueShape = "text"
	NumberValue  ValueShape = "number"
	ListValue    ValueShape = "list"
	CounterValue ValueShape = "counter"
	GrowOnlyList ValueShape = "grow-only-list"
)

type FieldRole struct {
	Owner       FieldOwner
	Shape       ValueShape
	NeedsReason bool
}

func (r FieldRole) IsCounter() bool {
	return r.Shape == CounterValue
}

func (r FieldRole) IsGrowOnly() bool {
	return r.Shape == GrowOnlyList
}

func (r FieldRole) IsStamp() bool {
	return r.Owner == LoopStampOwned || r.Owner == OperatorStampOwned
}

const (
	RouteField                   = "route"
	RouteConsoleAutoValue        = "console"
	RoutedReasonField            = "routed_reason"
	RoutedCycleField             = "routed_cycle"
	RoutedAtField                = "routed_at"
	FailureCountField            = "failure_count"
	LastFailureReasonField       = "last_failure_reason"
	LastFailureClassField        = "last_failure_class"
	LastFailureFingerprintField  = "last_failure_fingerprint"
	LastFailureRungField         = "last_failure_rung"
	LastFailureCycleField        = "last_failure_cycle"
	LastFailureFindingsField     = "last_failure_findings"
	LastPrebuildCauseField       = "last_prebuild_cause"
	RetryPlanField               = "retry_plan"
	ContinuationField            = "continuation"
	ReleasedContinuationsField   = "released_continuations"
	ConsumedField                = "consumed"
	UnbackedField                = "unbacked"
	RetiredReasonField           = "retired_reason"
	RetiredCycleField            = "retired_cycle"
	GitSHAField                  = "git_sha"
	ProtectedFilesField          = "protected_files"
	TierField                    = "tier"
	PremiseVerifiedAtField       = "premise_verified_at"
	PremiseVerifiedSHAField      = "premise_verified_sha"
	PremiseVerifiedEvidenceField = "premise_verified_evidence"
	IntakeOverrideField          = "intake_override"
	LandedSHAField               = "landed_sha"
	RoutedByField                = "routed_by"
	EvidenceVerifiedField        = "evidence_verified"
	StaleDropCountField          = "stale_drop_count"
	BriefPathField               = "brief_path"
)

const (
	RoutedByLoop      = "loop"
	RoutedByOperator  = "operator"
	NoWorkRoutePrefix = "lane triage (cycle "
)

var (
	curated       = func(shape ValueShape) FieldRole { return FieldRole{Owner: CuratorOwned, Shape: shape} }
	priorityField = func(shape ValueShape) FieldRole {
		return FieldRole{Owner: CuratorOwned, Shape: shape, NeedsReason: true}
	}
	loopStamp     = FieldRole{Owner: LoopStampOwned}
	loopCounter   = FieldRole{Owner: LoopStampOwned, Shape: CounterValue}
	loopGrowOnly  = FieldRole{Owner: LoopStampOwned, Shape: GrowOnlyList}
	operatorStamp = FieldRole{Owner: OperatorStampOwned}
)

var fieldRoles = map[string]FieldRole{
	"id":             curated(TextValue),
	"title":          curated(TextValue),
	"summary":        curated(TextValue),
	"fix":            curated(TextValue),
	"priority_class": priorityField(TextValue),
	"weight":         priorityField(NumberValue),
	"acceptance":     curated(ListValue),
	"files":          curated(ListValue),
	"deps":           curated(ListValue),
	"connects_to":    curated(ListValue),
	"interface":      curated(ListValue),

	RouteField:                  loopStamp,
	RoutedReasonField:           loopStamp,
	RoutedCycleField:            loopStamp,
	RoutedAtField:               loopStamp,
	FailureCountField:           loopCounter,
	LastFailureReasonField:      loopStamp,
	LastFailureClassField:       loopStamp,
	LastFailureFingerprintField: loopStamp,
	LastFailureRungField:        loopStamp,
	LastFailureCycleField:       loopStamp,
	LastFailureFindingsField:    loopStamp,
	LastPrebuildCauseField:      loopStamp,
	RetryPlanField:              loopStamp,
	ContinuationField:           loopStamp,
	ReleasedContinuationsField:  loopStamp,
	ConsumedField:               loopStamp,
	UnbackedField:               loopStamp,
	RetiredReasonField:          loopStamp,
	RetiredCycleField:           loopStamp,
	GitSHAField:                 loopStamp,
	LandedSHAField:              loopStamp,
	RoutedByField:               loopStamp,
	EvidenceVerifiedField:       loopStamp,
	StaleDropCountField:         loopCounter,
	ProtectedFilesField:         loopGrowOnly,
	TierField:                   loopStamp,
	BriefPathField:              loopStamp,

	PremiseVerifiedAtField:       operatorStamp,
	PremiseVerifiedSHAField:      operatorStamp,
	PremiseVerifiedEvidenceField: operatorStamp,
	IntakeOverrideField:          operatorStamp,
}

func RoleOf(key string) FieldRole {
	if role, listed := fieldRoles[key]; listed {
		return role
	}
	return FieldRole{Owner: AuthorOwned}
}

func FieldsNeedingReason() []string {
	var keys []string
	for _, key := range slices.Sorted(maps.Keys(fieldRoles)) {
		if fieldRoles[key].NeedsReason {
			keys = append(keys, key)
		}
	}
	return keys
}

func FieldsOwnedBy(owner FieldOwner) []string {
	var keys []string
	for _, key := range slices.Sorted(maps.Keys(fieldRoles)) {
		if fieldRoles[key].Owner == owner {
			keys = append(keys, key)
		}
	}
	return keys
}
