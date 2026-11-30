package redact_test

import (
	"encoding/base64"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/redact"
)

const (
	randomTokenCount   = 10000
	randomTokenBytes   = 30
	randomTokenFloor   = 9990
	accountPlaceholder = "[ACCOUNT]"
)

func randomTokens(n int) []string {
	rng := rand.New(rand.NewPCG(20261130, 15))
	tokens := make([]string, n)
	for i := range tokens {
		raw := make([]byte, randomTokenBytes)
		for j := range raw {
			raw[j] = byte(rng.UintN(256))
		}
		tokens[i] = base64.RawURLEncoding.EncodeToString(raw)
	}
	return tokens
}

func TestScan_FlagsRandomTokens(t *testing.T) {
	t.Parallel()
	caught := 0
	for _, token := range randomTokens(randomTokenCount) {
		if len(token) != 40 {
			t.Fatalf("fixture token %q must have 40 characters", token)
		}
		out, findings := redact.Scan("value " + token + " end")
		if len(findings) > 0 && !strings.Contains(out, token) {
			caught++
		}
	}
	if caught < randomTokenFloor {
		t.Errorf("Scan caught %d of %d random tokens, want at least %d", caught, randomTokenCount, randomTokenFloor)
	}
}

func TestScan_EverySecretPatternStillRedacts(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ line, secret string }{
		"sk key":          {"key sk-livesecret0123456789ABCDEF end", "sk-livesecret0123456789ABCDEF"},
		"aws key":         {"id AKIAABCDEFGHIJKLMNOP end", "AKIAABCDEFGHIJKLMNOP"},
		"github token":    {"tok ghp_abcdefghijklmnopqrstuvwx end", "ghp_abcdefghijklmnopqrstuvwx"},
		"github pat":      {"tok github_pat_abcdefghijklmnopqrstuvwx end", "github_pat_abcdefghijklmnopqrstuvwx"},
		"slack token":     {"tok xoxb-1234567890-abcdefghij end", "xoxb-1234567890-abcdefghij"},
		"slack app token": {"tok xapp-1234567890-abcdefghij end", "xapp-1234567890-abcdefghij"},
		"jwt":             {"tok eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.sig end", "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0"},
		"private key":     {"-----BEGIN RSA PRIVATE KEY----- body", "-----BEGIN RSA PRIVATE KEY-----"},
		"key value pair":  {"password=hunter2hunter2 end", "hunter2hunter2"},
		"auth header":     {"authorization: Bearer-abc123def456 end", "Bearer-abc123def456"},
	}
	for name, tc := range cases {
		out, findings := redact.Scan(tc.line)
		if strings.Contains(out, tc.secret) {
			t.Errorf("%s: Scan left %q in %q", name, tc.secret, out)
		}
		if !strings.Contains(out, redact.Token) || len(findings) == 0 {
			t.Errorf("%s: Scan must mark the redaction with %q and report a finding, got %q with %d findings", name, redact.Token, out, len(findings))
		}
		if again, left := redact.Scan(out); again != out || len(left) != 0 {
			t.Errorf("%s: Scan must be idempotent, got %q then %q with %d findings", name, out, again, len(left))
		}
	}
}

func TestScan_ReplacesEachAccountForm(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ in, want string }{
		"users path":     {"open /Users/jdoe/ai/x.log now", "open /Users/" + accountPlaceholder + "/ai/x.log now"},
		"home path":      {"open /home/runner/work/x.log now", "open /home/" + accountPlaceholder + "/work/x.log now"},
		"project folder": {"dir -Users-jdoe-ai-claude-evolve-loop-runtime", "dir -Users-" + accountPlaceholder + "-ai-claude-evolve-loop-runtime"},
	}
	for name, tc := range cases {
		out, findings := redact.Scan(tc.in)
		if out != tc.want {
			t.Errorf("%s: Scan gave %q, want %q", name, out, tc.want)
		}
		if len(findings) == 0 {
			t.Errorf("%s: Scan must report the account as a finding", name)
		}
		if again, left := redact.Scan(out); again != out || len(left) != 0 {
			t.Errorf("%s: Scan must be idempotent, got %q then %q with %d findings", name, out, again, len(left))
		}
	}
	const plain = "run /usr/local/bin/evolve and read /var/log/system.log"
	if out, findings := redact.Scan(plain); out != plain || len(findings) != 0 {
		t.Errorf("Scan changed text with no account: %q with %d findings", out, len(findings))
	}
}
