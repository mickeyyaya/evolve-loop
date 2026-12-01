package policy

import (
	"errors"
	"os"
	"testing"
)

func TestIntegrationMainSource_DefaultsToGitHubAndRejectsUnknownWords(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, json, want string
		wantErr          bool
	}{
		{"absent block is github", `{}`, MainSourceGitHub, false},
		{"empty block is github", `{"integration":{}}`, MainSourceGitHub, false},
		{"github", `{"integration":{"main_source":"github"}}`, MainSourceGitHub, false},
		{"local", `{"integration":{"main_source":"local"}}`, MainSourceLocal, false},
		{"unknown word fails closed", `{"integration":{"main_source":"origin"}}`, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := loadCIWatchPolicy(t, c.json).IntegrationMainSource()
			if (err != nil) != c.wantErr || got != c.want {
				t.Fatalf("IntegrationMainSource() = %q, %v; want %q, err=%v", got, err, c.want, c.wantErr)
			}
			if err != nil && !errors.Is(err, errInvalidMainSource) {
				t.Errorf("the error must wrap errInvalidMainSource: %v", err)
			}
		})
	}
}

func TestIntegrationMainSource_AResolvedLiteralBlockResolves(t *testing.T) {
	t.Parallel()
	literal := Policy{Integration: &IntegrationPolicy{MainSource: MainSourceLocal}}

	if got, err := literal.IntegrationMainSource(); err != nil || got != MainSourceLocal {
		t.Errorf("a literal IntegrationPolicy must resolve: %q, %v", got, err)
	}
}

func TestIntegrationPolicy_RefusesAnUnknownKeyOfTheBlock(t *testing.T) {
	t.Parallel()
	path := t.TempDir() + "/policy.json"
	if err := os.WriteFile(path, []byte(`{"integration":{"main":"local"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("Load = %v, want ErrUnknownKey", err)
	}
}
