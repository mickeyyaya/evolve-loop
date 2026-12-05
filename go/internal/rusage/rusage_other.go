//go:build !unix

package rusage

import "os"

func usageOf(*os.ProcessState, string) (Usage, bool) {
	return Usage{}, false
}

func ExitCode(ps *os.ProcessState) int {
	if ps == nil {
		return -1
	}
	return ps.ExitCode()
}
