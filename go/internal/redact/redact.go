// Package redact is the one redaction leaf of the repository: Scan is the one rule for secrets, entropy runs and account names.
// See docs/architecture/packages/internal-redact.md.
package redact

import (
	"math"
	"regexp"
	"strings"
)

const Token = "[REDACTED]"

const (
	accountToken      = "[ACCOUNT]"
	KindAccount       = "account"
	KindSecret        = "secret"
	KindEntropy       = "entropy"
	entropyMinBits    = 4.0
	hexCommitLen      = 40
	hexDigestLen      = 64
	partMaxLen        = 10
	entropyRunPattern = `[A-Za-z0-9+/=_-]{32,}`
)

var secretREs = []*regexp.Regexp{
	regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{10,}`),
	regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs)_[A-Za-z0-9]{20,}\b`),
	regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}\b`),
	regexp.MustCompile(`\bxox[a-z]-[A-Za-z0-9-]{10,}`),
	regexp.MustCompile(`\bxapp-[A-Za-z0-9-]{10,}`),
	regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]*`),
	regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
}

var kvSecretRE = regexp.MustCompile(`(?i)\b(access[_-]?token|refresh[_-]?token|id[_-]?token|client[_-]?secret|private[_-]?key|api[_-]?key|credential|secret|token|password|passwd|authorization)(\s*[:=]\s*)\S+`)

var (
	entropyRunRE   = regexp.MustCompile(entropyRunPattern)
	hexRunRE       = regexp.MustCompile(`^[0-9a-fA-F]+$`)
	uuidRE         = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	goTestNameRE   = regexp.MustCompile(`^(?:Test|Benchmark|Fuzz|Example)(?:[A-Z0-9_][A-Za-z0-9_]*)?$`)
	sameCaseRE     = regexp.MustCompile(`^(?:[a-z0-9]+|[A-Z0-9]+)$`)
	lowerAlnumRE   = regexp.MustCompile(`^[a-z0-9_-]+$`)
	wordSequenceRE = regexp.MustCompile(`^(?:[A-Z][a-z]{2,}|[A-Z]{2,}|[a-z]{3,}|[0-9]+)+$`)
)

type accountRule struct {
	re   *regexp.Regexp
	repl string
}

var accountRules = []accountRule{
	{regexp.MustCompile(`(/(?:Users|home)/)[^/\s\[\]]+`), "${1}" + accountToken},
	{regexp.MustCompile(`(-Users-)[^-/\s\[\]]+(-)`), "${1}" + accountToken + "${2}"},
}

type Finding struct {
	Kind string
}

var stages = []struct {
	kind  string
	apply func(string) (string, int)
}{
	{KindAccount, replaceAccounts},
	{KindSecret, replaceSecrets},
	{KindEntropy, replaceEntropyRuns},
}

func Scan(s string) (string, []Finding) {
	var findings []Finding
	for _, stage := range stages {
		var n int
		s, n = stage.apply(s)
		for i := 0; i < n; i++ {
			findings = append(findings, Finding{Kind: stage.kind})
		}
	}
	return s, findings
}

func Secrets(s string) string {
	for _, re := range secretREs {
		s = re.ReplaceAllString(s, Token)
	}
	return kvSecretRE.ReplaceAllString(s, "${1}${2}"+Token)
}

func replaceAccounts(s string) (string, int) {
	n := 0
	for _, rule := range accountRules {
		n += len(rule.re.FindAllStringIndex(s, -1))
		s = rule.re.ReplaceAllString(s, rule.repl)
	}
	return s, n
}

func replaceSecrets(s string) (string, int) {
	out := Secrets(s)
	if out == s {
		return s, 0
	}
	return out, max(1, strings.Count(out, Token)-strings.Count(s, Token))
}

func EntropyRuns(s string) []string {
	var flagged []string
	for _, run := range entropyRunRE.FindAllString(s, -1) {
		if isRandomRun(run) {
			flagged = append(flagged, run)
		}
	}
	return flagged
}

func replaceEntropyRuns(s string) (string, int) {
	n := 0
	out := entropyRunRE.ReplaceAllStringFunc(s, func(run string) string {
		if !isRandomRun(run) {
			return run
		}
		n++
		return Token
	})
	return out, n
}

func isRandomRun(run string) bool {
	return shannonBits(run) >= entropyMinBits && !parsesAsPlain(run)
}

func parsesAsPlain(run string) bool {
	return isHexDigest(run) || uuidRE.MatchString(run) || isSegmented(run)
}

func isHexDigest(run string) bool {
	return (len(run) == hexCommitLen || len(run) == hexDigestLen) && hexRunRE.MatchString(run)
}

func isSegmented(run string) bool {
	segments := strings.Split(run, "/")
	inPath := len(segments) > 1
	for _, segment := range segments {
		if !isPlainSegment(segment, inPath) {
			return false
		}
	}
	return true
}

func isPlainSegment(segment string, inPath bool) bool {
	if isHexDigest(segment) || uuidRE.MatchString(segment) || goTestNameRE.MatchString(segment) || (inPath && lowerAlnumRE.MatchString(segment)) {
		return true
	}
	for _, part := range strings.FieldsFunc(segment, isSeparator) {
		if !isPlainPart(part) {
			return false
		}
	}
	return true
}

func isPlainPart(part string) bool {
	return wordSequenceRE.MatchString(part) || (len(part) <= partMaxLen && sameCaseRE.MatchString(part))
}

func isSeparator(r rune) bool { return r == '-' || r == '_' }

func shannonBits(run string) float64 {
	counts := map[byte]int{}
	for i := 0; i < len(run); i++ {
		counts[run[i]]++
	}
	n := float64(len(run))
	bits := 0.0
	for _, c := range counts {
		p := float64(c) / n
		bits -= p * math.Log2(p)
	}
	return bits
}
