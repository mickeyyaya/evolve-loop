package main

import (
	"io"
	"os"
)

func dispatch(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return dispatchWith(defaultDispatchGate, args, stdin, stdout, stderr)
}

func main() {
	os.Exit(dispatch(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
