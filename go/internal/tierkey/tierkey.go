package tierkey

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/testkey"
)

func GoEnv(ctx context.Context, run sysexec.RunFunc, moduleDir string) (version string, env map[string]string, err error) {
	out, err := sysexec.Output(ctx, run, moduleDir, "go", "env", "-json")
	if err != nil {
		return "", nil, err
	}
	var listed map[string]string
	if err := json.Unmarshal([]byte(out), &listed); err != nil {
		return "", nil, fmt.Errorf("go env -json: %w", err)
	}
	env = map[string]string{}
	for _, name := range testkey.BuildEnvNames() {
		env[name] = listed[name]
	}
	return listed["GOVERSION"], env, nil
}
