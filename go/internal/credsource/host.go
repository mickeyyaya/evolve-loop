package credsource

import (
	"context"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	return sysexec.Command(ctx, name, args...).Output()
}

func HomeFile(home string) FileReader {
	return func(path string) ([]byte, os.FileMode, error) {
		if !filepath.IsAbs(path) {
			path = filepath.Join(home, path)
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, 0, err
		}
		data, err := os.ReadFile(path)
		return data, info.Mode().Perm(), err
	}
}
