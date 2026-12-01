package credsource_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/credsource"
)

func TestCredsource_NamesEachExportedConstAndSentinel(t *testing.T) {
	t.Parallel()
	if credsource.EnvToken != "GH_TOKEN" {
		t.Errorf("EnvToken = %q", credsource.EnvToken)
	}
	sentinels := []error{credsource.ErrItemMissing, credsource.ErrFileMode, credsource.ErrUnsupportedOS}
	for i, a := range sentinels {
		for _, b := range sentinels[i+1:] {
			if errors.Is(a, b) {
				t.Errorf("%v and %v must be distinct", a, b)
			}
		}
	}
	var _ credsource.Source = credsource.Keychain{}
	var _ credsource.Source = credsource.LibSecret{}
	var _ credsource.Source = credsource.CredentialManager{}
	var _ credsource.Runner = func(context.Context, string, ...string) ([]byte, error) { return nil, nil }
}
