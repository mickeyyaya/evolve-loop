package ciparity

import (
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/tierreuse"
)

func CIEnv(environ []string) []string {
	values := make(map[string]string, len(environ))
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok {
			values[k] = v
		}
	}
	env := make([]string, 0, len(tierreuse.CIEnvAllowlist))
	for _, k := range tierreuse.CIEnvAllowlist {
		if v, ok := values[k]; ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}
