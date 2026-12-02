package landcmd

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

var ErrPRAtLocalSource = errors.New("integration.main_source is local, and the pr verbs call GitHub, so they refuse until the release")

func prSourceCheck(root string) error {
	main, err := mainsource.Resolve(context.Background(), root)
	if err != nil {
		return fmt.Errorf("resolve integration.main_source: %w", err)
	}
	if main.Source == policy.MainSourceLocal {
		return ErrPRAtLocalSource
	}
	return nil
}

func refusePRAtLocalSource(prefix, root string, stderr io.Writer) (int, bool) {
	err := prSourceCheck(root)
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", prefix, err)
	}
	switch {
	case errors.Is(err, ErrPRAtLocalSource):
		return exitRefused, true
	case err != nil:
		return exitIO, true
	}
	return exitOK, false
}
