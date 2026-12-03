// Command spawnshim stands in for git and go on PATH, counts one spawn for the package in TESTRUSAGE_PKG, then execs the real binary.
// See docs/architecture/packages/cmd-spawnshim.md.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/mickeyyaya/evolve-loop/go/internal/testtelemetry"
)

const (
	pkgEnv            = testtelemetry.PackageEnv
	outEnv            = testtelemetry.SpawnOutEnv
	pathEnv           = "PATH"
	exitNotFound      = 127
	executableBits    = 0o111
	modeAppendCreate  = os.O_WRONLY | os.O_APPEND | os.O_CREATE
	recordPermissions = 0o644
)

var ErrRealBinaryNotFound = errors.New("spawnshim: real binary not found on PATH")

var (
	exitProcess    = os.Exit
	execProcess    = syscall.Exec
	executablePath = os.Executable
)

func main() {
	exitProcess(run(os.Args, os.Environ(), os.Stderr))
}

func run(args, environ []string, stderr io.Writer) int {
	name := filepath.Base(args[0])
	self, err := selfInfo()
	if err != nil {
		fmt.Fprintf(stderr, "spawnshim: %v\n", err)
		return exitNotFound
	}
	target, err := realBinary(name, lookupEnv(environ, pathEnv), self)
	if err != nil {
		fmt.Fprintf(stderr, "spawnshim: %s: %v\n", name, err)
		return exitNotFound
	}
	recordSpawn(name, environ)
	argv := append([]string{name}, args[1:]...)
	err = execProcess(target, argv, environ)
	fmt.Fprintf(stderr, "spawnshim: %v\n", err)
	return exitNotFound
}

func lookupEnv(environ []string, key string) string {
	for _, entry := range environ {
		if value, ok := strings.CutPrefix(entry, key+"="); ok {
			return value
		}
	}
	return ""
}

func selfInfo() (os.FileInfo, error) {
	path, err := executablePath()
	if err != nil {
		return nil, err
	}
	return os.Stat(path)
}

func realBinary(name, pathList string, self os.FileInfo) (string, error) {
	for _, dir := range filepath.SplitList(pathList) {
		if dir == "" {
			continue
		}
		candidate := filepath.Join(dir, name)
		info, err := os.Stat(candidate)
		if err != nil || info.IsDir() || info.Mode()&executableBits == 0 || os.SameFile(info, self) {
			continue
		}
		return candidate, nil
	}
	return "", ErrRealBinaryNotFound
}

func recordSpawn(tool string, environ []string) {
	pkg, out := lookupEnv(environ, pkgEnv), lookupEnv(environ, outEnv)
	if pkg == "" || out == "" {
		return
	}
	f, err := os.OpenFile(out, modeAppendCreate, recordPermissions)
	if err != nil {
		return
	}
	_, _ = f.WriteString(pkg + "\t" + tool + "\n")
	_ = f.Close()
}
