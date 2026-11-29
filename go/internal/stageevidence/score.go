// Package stageevidence records and seals shadow-stage evidence hash chains, computes decision version digests, and scores stage readiness.
package stageevidence

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
)

type Kind string

const (
	KindDecision Kind = "decision"
	KindLate     Kind = "late"
	KindOpen     Kind = "open"
	KindClose    Kind = "close"
)

type Class string

const (
	ClassNone      Class = "none"
	ClassFalseStop Class = "false_stop"
	ClassEscape    Class = "escape"
	ClassConflict  Class = "conflict"
)

type NotReadyReason string

const (
	ReasonConflictsUnmeasured NotReadyReason = "conflicts_unmeasured"
)

var (
	ErrBrokenChain    = errors.New("broken chain")
	ErrEmptyChain     = errors.New("empty chain")
	ErrTrailingData   = errors.New("trailing data in policy JSON")
	ErrMissingPackage = errors.New("missing package in closure")
	ErrLedgerBroken   = errors.New("ledger broken")
	ErrCorruptStore   = errors.New("corrupt evidence store")
)

type BrokenChainError struct {
	Scope ScopeKey
	Seq   int
}

func (e *BrokenChainError) Error() string {
	return fmt.Sprintf("broken chain at %s %d seq %d", e.Scope.Kind, e.Scope.ID, e.Seq)
}

func (e *BrokenChainError) Unwrap() error {
	return ErrBrokenChain
}

const (
	ErrorCodeUntyped      = "error"
	ErrorCodeBrokenChain  = "broken-chain"
	ErrorCodeEmptyChain   = "empty-chain"
	ErrorCodeLedgerBroken = "ledger-broken"
	ErrorCodeCorruptStore = "corrupt-store"
)

func ErrorCode(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrBrokenChain) {
		return ErrorCodeBrokenChain
	}
	if errors.Is(err, ErrEmptyChain) {
		return ErrorCodeEmptyChain
	}
	if errors.Is(err, ErrLedgerBroken) {
		return ErrorCodeLedgerBroken
	}
	if errors.Is(err, ErrCorruptStore) {
		return ErrorCodeCorruptStore
	}
	return ErrorCodeUntyped
}

type Record struct {
	Scope   ScopeKind         `json:"scope,omitempty"`
	ID      int               `json:"id"`
	Session string            `json:"session,omitempty"`
	Key     string            `json:"key"`
	Version string            `json:"version"`
	Kind    Kind              `json:"kind"`
	Seq     int               `json:"seq"`
	Fields  map[string]string `json:"fields,omitempty"`
	Prev    string            `json:"prev,omitempty"`
	Hash    string            `json:"hash,omitempty"`
}

type Outcome struct {
	Scope          ScopeKind `json:"scope,omitempty"`
	ID             int       `json:"id"`
	Shipped        bool      `json:"shipped,omitempty"`
	Incomplete     bool      `json:"incomplete,omitempty"`
	Failed         []string  `json:"failed,omitempty"`
	Routed         []string  `json:"routed,omitempty"`
	RoutesMeasured bool      `json:"routes_measured,omitempty"`
}

type Chain struct {
	Records     []Record  `json:"records,omitempty"`
	Outcomes    []Outcome `json:"outcomes,omitempty"`
	Digest      string    `json:"-"`
	preverified bool
}

func PreverifiedChain(records []Record, outcomes []Outcome, digest string) Chain {
	return Chain{Records: records, Outcomes: outcomes, Digest: digest, preverified: true}
}

type Case struct {
	Class Class     `json:"class"`
	Scope ScopeKind `json:"scope,omitempty"`
	ID    int       `json:"id"`
	Seq   int       `json:"seq"`
}

type Result struct {
	Key              string         `json:"key"`
	Scorer           string         `json:"scorer"`
	Version          string         `json:"version"`
	ChainDigest      string         `json:"chain_digest,omitempty"`
	Error            string         `json:"error,omitempty"`
	Ready            bool           `json:"ready"`
	NotReady         NotReadyReason `json:"not_ready,omitempty"`
	FirstID          int            `json:"first_id"`
	LastID           int            `json:"last_id"`
	Decisions        int            `json:"decisions"`
	FalseStops       int            `json:"false_stops"`
	Escapes          int            `json:"escapes"`
	Conflicts        int            `json:"conflicts"`
	IncompleteScopes []string       `json:"incomplete_scopes,omitempty"`
	Cases            []Case         `json:"cases,omitempty"`
	Late             []Record       `json:"late,omitempty"`
	OtherVersions    map[string]int `json:"other_versions,omitempty"`
}

type Scorer interface {
	Name() string
	Classify(Record, Outcome) Class
}

type defaultScorer struct{}

func (defaultScorer) Name() string {
	return "default"
}

const (
	FieldWouldHold = "would_hold"
	FieldWouldStop = "would_stop"
	FieldWouldSkip = "would_skip"
	FieldItem      = "item"
	FieldCheck     = "check"
	ItemSeparator  = ","
)

func (defaultScorer) Classify(rec Record, out Outcome) Class {
	if rec.Fields[FieldWouldHold] == "true" && anyRouted(rec.Fields[FieldItem], out.Routed) {
		return ClassConflict
	}
	if rec.Fields[FieldWouldStop] == "true" && out.Shipped {
		return ClassFalseStop
	}
	if rec.Fields[FieldWouldSkip] == "true" && rec.Fields[FieldCheck] != "" && slices.Contains(out.Failed, rec.Fields[FieldCheck]) {
		return ClassEscape
	}
	return ClassNone
}

func anyRouted(items string, routed []string) bool {
	for _, item := range strings.Split(items, ItemSeparator) {
		if item != "" && slices.Contains(routed, item) {
			return true
		}
	}
	return false
}

func DefaultScorer() Scorer {
	return defaultScorer{}
}

func ScorerFor(_ string) Scorer {
	return DefaultScorer()
}

func DependsOnConflict(key string) bool {
	return key == "held_proposals.stage"
}

type hashedRecord struct {
	Scope   ScopeKind         `json:"scope,omitempty"`
	ID      int               `json:"id"`
	Session string            `json:"session,omitempty"`
	Key     string            `json:"key"`
	Version string            `json:"version"`
	Kind    Kind              `json:"kind"`
	Seq     int               `json:"seq"`
	Fields  map[string]string `json:"fields,omitempty"`
	Prev    string            `json:"prev,omitempty"`
}

var unhashedRecordFields = []string{"Hash"}

func computeRecordHash(r Record) string {
	payload, _ := json.Marshal(hashedRecord{
		Scope:   r.Scope,
		ID:      r.ID,
		Session: r.Session,
		Key:     r.Key,
		Version: r.Version,
		Kind:    r.Kind,
		Seq:     r.Seq,
		Fields:  r.Fields,
		Prev:    r.Prev,
	})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func Link(prev string, r Record) Record {
	r.Prev = prev
	r.Hash = computeRecordHash(r)
	return r
}

func VerifyChain(chain Chain) error {
	if len(chain.Records) == 0 {
		return ErrEmptyChain
	}
	prevByScope := map[ScopeKey]string{}
	for _, r := range chain.Records {
		scope := r.ScopeKey()
		if r.Prev != prevByScope[scope] || r.Hash == "" || r.Hash != computeRecordHash(r) {
			return &BrokenChainError{Scope: scope, Seq: r.Seq}
		}
		prevByScope[scope] = r.Hash
	}
	return nil
}

func indexOutcomes(list []Outcome) (map[ScopeKey]Outcome, []string) {
	byScope := make(map[ScopeKey]Outcome, len(list))
	var incomplete []ScopeKey
	seenIncomplete := map[ScopeKey]bool{}
	for _, o := range list {
		scope := o.ScopeKey()
		byScope[scope] = o
		if o.Incomplete && !seenIncomplete[scope] {
			seenIncomplete[scope] = true
			incomplete = append(incomplete, scope)
		}
	}
	slices.SortFunc(incomplete, compareScopes)
	labels := make([]string, 0, len(incomplete))
	for _, scope := range incomplete {
		labels = append(labels, scope.String())
	}
	return byScope, labels
}

func tallyRecord(res *Result, r Record, out Outcome, scorer Scorer) {
	res.Decisions++
	if DependsOnConflict(r.Key) && !out.RoutesMeasured {
		res.NotReady = ReasonConflictsUnmeasured
	}
	if res.FirstID == 0 || r.ID < res.FirstID {
		res.FirstID = r.ID
	}
	if r.ID > res.LastID {
		res.LastID = r.ID
	}
	c := scorer.Classify(r, out)
	switch c {
	case ClassFalseStop:
		res.FalseStops++
	case ClassEscape:
		res.Escapes++
	case ClassConflict:
		res.Conflicts++
	default:
		return
	}
	res.Cases = append(res.Cases, Case{Class: c, Scope: r.Scope, ID: r.ID, Seq: r.Seq})
}

func Score(chain Chain, version string, promotion gatecontract.Promotion, scorer Scorer) Result {
	if scorer == nil {
		scorer = DefaultScorer()
	}
	outcomes, incomplete := indexOutcomes(chain.Outcomes)
	res := Result{
		Scorer:           scorer.Name(),
		Version:          version,
		IncompleteScopes: incomplete,
	}
	if len(chain.Records) > 0 {
		res.Key = chain.Records[0].Key
		res.ChainDigest = chain.chainDigest()
	}
	for _, r := range chain.Records {
		if r.Kind == KindLate {
			res.Late = append(res.Late, r)
			continue
		}
		if r.Version != version {
			if res.OtherVersions == nil {
				res.OtherVersions = map[string]int{}
			}
			res.OtherVersions[r.Version]++
			continue
		}
		out := outcomes[r.ScopeKey()]
		if out.Incomplete || r.Kind != KindDecision {
			continue
		}
		tallyRecord(&res, r, out, scorer)
	}
	minDecisions := max(promotion.MinDecisions, 1)
	res.Ready = res.Decisions >= minDecisions &&
		res.Escapes <= promotion.MaxEscapes &&
		res.FalseStops <= promotion.MaxFalseStops &&
		res.Conflicts == 0 &&
		res.NotReady == ""
	return res
}

func Verify(ctx context.Context, reader ChainReader, key, version string, promotion gatecontract.Promotion, scorer Scorer) (Result, error) {
	if scorer == nil {
		scorer = DefaultScorer()
	}
	base := Result{Key: key, Scorer: scorer.Name(), Version: version}
	if reader == nil {
		base.Error = ErrorCode(ErrEmptyChain)
		return base, ErrEmptyChain
	}
	chain, err := reader.ReadChain(ctx, key)
	if err != nil {
		base.Error = ErrorCode(err)
		return base, err
	}
	if !chain.preverified {
		if verr := VerifyChain(chain); verr != nil {
			base.Error = ErrorCode(verr)
			return base, verr
		}
	}
	res := Score(chain, version, promotion, scorer)
	res.Key = key
	return res, nil
}

func (c Chain) chainDigest() string {
	if c.Digest != "" {
		return c.Digest
	}
	return c.Records[len(c.Records)-1].Hash
}
