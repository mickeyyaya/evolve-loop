package signalcenter

import (
	"os"
	"path/filepath"
)

type LockCaller string

const (
	LockCallerGate        LockCaller = "gate"
	LockCallerBeforeClose LockCaller = "before-close"
	LockCallerSeat        LockCaller = "seat"
	LockCallerConsole     LockCaller = "console"
)

func (c LockCaller) IsGate() bool { return c == "" || c == LockCallerGate }

func NewWorkspace(workspace string) *Center {
	c := New(WithPID(os.Getpid()))
	path := filepath.Join(workspace, StreamFileName)
	c.Subscribe(c.NDJSONSink(func(int) string { return path }))
	return c
}
