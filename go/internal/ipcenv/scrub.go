package ipcenv

import (
	"os"
	"strings"
)

const namespace = "EVOLVE_"

func Scrub(environ []string) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		if strings.HasPrefix(kv, namespace) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

var credentialSuffixes = []string{"_API_KEY", "_TOKEN", "_SECRET", "_PASSWORD"}

func IsCredentialName(name string) bool {
	upper := strings.ToUpper(name)
	for _, suffix := range credentialSuffixes {
		if strings.HasSuffix(upper, suffix) {
			return true
		}
	}
	return false
}

func GoTestEnv(extra ...string) []string {
	kept := Keep(Scrub(os.Environ()), func(name string) bool { return !IsCredentialName(name) })
	return append(kept, extra...)
}

func Keep(environ []string, allowed func(name string) bool) []string {
	out := make([]string, 0, len(environ))
	for _, kv := range environ {
		if name, _, ok := strings.Cut(kv, "="); ok && name != "" && allowed(name) {
			out = append(out, kv)
		}
	}
	return out
}
