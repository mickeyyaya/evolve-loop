package policy

import (
	"errors"
	"fmt"
)

const (
	MainSourceGitHub = "github"
	MainSourceLocal  = "local"
)

var errInvalidMainSource = errors.New("policy: integration.main_source must be github or local")

type IntegrationPolicy struct {
	MainSource string `json:"main_source,omitempty"`
}

func (p Policy) IntegrationMainSource() (string, error) {
	if p.Integration == nil || p.Integration.MainSource == "" {
		return MainSourceGitHub, nil
	}
	switch v := p.Integration.MainSource; v {
	case MainSourceGitHub, MainSourceLocal:
		return v, nil
	default:
		return "", fmt.Errorf("%w, got %q", errInvalidMainSource, v)
	}
}
