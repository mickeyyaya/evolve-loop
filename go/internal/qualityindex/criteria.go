package qualityindex

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
)

type Verifier string

const (
	VerifierAudit  Verifier = "audit"
	VerifierKernel Verifier = "kernel"
	VerifierBoth   Verifier = "both"

	CappedScore       = 3
	versionPrefix     = "quality-index@"
	versionHexLength  = 12
	acceptTaskPattern = "G-ACCEPT.<task>."
)

type criterion struct {
	id        string
	verifier  Verifier
	dimension string
	neverNA   bool
}

var criteria = []criterion{
	{acceptTaskPattern + "<n>", VerifierAudit, "correctness", true},
	{acceptTaskPattern + "eval", VerifierAudit, "correctness", false},
	{"G-EVAL", VerifierBoth, "test-quality", false},
	{"G-ACS", VerifierKernel, "correctness", true},
	{"G-PRED", VerifierAudit, "test-quality", false},
	{"G-GOAL", VerifierAudit, "correctness", false},
	{"G-GATE", VerifierAudit, "architecture", false},
	{"G-SCOPE", VerifierBoth, "security", true},
	{"G-DISPO", VerifierKernel, "correctness", false},
	{"G-CONST", VerifierAudit, "correctness", true},
	{"G-EXPL", VerifierAudit, "docs-consistency", false},
	{"G-DOCS", VerifierAudit, "docs-consistency", false},
	{"G-COMMENT", VerifierBoth, "maintainability", true},
	{"G-SIZE", VerifierKernel, "maintainability", true},
}

const (
	kindTest    = "test"
	kindCommand = "command"
	kindMutant  = "mutant"
	kindPath    = "path"
	kindDiff    = "diff"
	kindKernel  = "kernel"
)

var certificateKinds = []string{kindTest, kindCommand, kindMutant, kindPath, kindDiff, kindKernel}

var acceptID = regexp.MustCompile(`^G-ACCEPT\.(.+)\.(eval|[0-9]+)$`)

func CriterionIDs() []string {
	ids := make([]string, len(criteria))
	for i, c := range criteria {
		ids[i] = c.id
	}
	return ids
}

func CriterionVerifier(id string) (Verifier, bool) {
	c, ok := lookupCriterion(id)
	return c.verifier, ok
}

func CriterionDimension(id string) (string, bool) {
	c, ok := lookupCriterion(id)
	return c.dimension, ok
}

func CriterionNeverNA(id string) bool {
	c, ok := lookupCriterion(id)
	return ok && c.neverNA
}

func CertificateKinds() []string {
	return append([]string(nil), certificateKinds...)
}

func StandardVersion(skillBytes, compactBytes []byte) string {
	h := sha256.New()
	h.Write(skillBytes)
	h.Write(compactBytes)
	return versionPrefix + hex.EncodeToString(h.Sum(nil))[:versionHexLength]
}

func CapFailedCriteria(scores Scores, failed []string) []string {
	var problems []string
	for _, id := range failed {
		c, ok := lookupCriterion(id)
		if !ok {
			problems = append(problems, fmt.Sprintf("criterion %q is not a gate criterion; the criteria are %v", id, CriterionIDs()))
			continue
		}
		if s, scored := scores[c.dimension]; scored && !s.NA && s.Value > CappedScore {
			problems = append(problems, fmt.Sprintf("dimension %s scores %d but criterion %s FAILed: a FAIL caps its dimension at %d", c.dimension, s.Value, id, CappedScore))
		}
	}
	return problems
}

func lookupCriterion(id string) (criterion, bool) {
	key := id
	if m := acceptID.FindStringSubmatch(id); m != nil {
		key = acceptTaskPattern + "<n>"
		if m[2] == "eval" {
			key = acceptTaskPattern + "eval"
		}
	}
	for _, c := range criteria {
		if c.id == key {
			return c, true
		}
	}
	return criterion{}, false
}
