package cliroute

import "github.com/mickeyyaya/evolve-loop/go/internal/lanetime"

func headroom(evolveDir string) error {
	_, err := lanetime.BaseOf(evolveDir, 0, 0)
	return err
}
