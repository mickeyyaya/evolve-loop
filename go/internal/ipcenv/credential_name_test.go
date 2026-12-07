package ipcenv_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
)

func TestIsCredentialName(t *testing.T) {
	cases := map[string]bool{
		"BRAVE_API_KEY":               true,
		"serpapi_api_key":             true,
		"CLAUDE_CODE_MESSAGING_TOKEN": true,
		"DB_PASSWORD":                 true,
		"APP_SECRET":                  true,
		"ENVPROBE_SECRETARY":          false,
		"ENVPROBE_TOKENIZER_MODE":     false,
		"PATH":                        false,
		"GOFLAGS":                     false,
	}
	for name, want := range cases {
		if got := ipcenv.IsCredentialName(name); got != want {
			t.Errorf("IsCredentialName(%q) = %v, want %v", name, got, want)
		}
	}
}
