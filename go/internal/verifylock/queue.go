package verifylock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
)

const queueSuffix = ".queue"

const tempPrefix = "."

const staleTempAge = time.Minute

var (
	flock      = syscall.Flock
	renameFile = os.Rename
	mkdirAll   = os.MkdirAll
)

type ticket struct {
	dir  string
	name string
	file *os.File
}

func QueueDir(lockPath string) string {
	return queueDirFor(lockPath)
}

func queueDirFor(lockPath string) string {
	base := filepath.Base(lockPath)
	return filepath.Join(filepath.Dir(lockPath), strings.TrimSuffix(base, filepath.Ext(base))+queueSuffix)
}

func enqueue(dir string) (*ticket, error) {
	name := shipwindow.NextTicketName(time.Now(), os.Getpid())
	temp := filepath.Join(dir, tempPrefix+name)
	f, err := createTemp(dir, temp)
	if errors.Is(err, os.ErrNotExist) {
		f, err = createTemp(dir, temp)
	}
	if err != nil {
		return nil, err
	}
	if err := flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		discard(f, temp)
		return nil, err
	}
	if err := renameFile(temp, filepath.Join(dir, name)); err != nil {
		discard(f, temp)
		return nil, err
	}
	return &ticket{dir: dir, name: name, file: f}, nil
}

func createTemp(dir, temp string) (*os.File, error) {
	if err := mkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o644)
}

func discard(f *os.File, path string) {
	_ = os.Remove(path)
	_ = f.Close()
}

func (t *ticket) remove() {
	if t == nil {
		return
	}
	_ = os.Remove(filepath.Join(t.dir, t.name))
	_ = t.file.Close()
	_ = os.Remove(t.dir)
}

func (t *ticket) sweepAndRank() (position, length int, err error) {
	entries, err := os.ReadDir(t.dir)
	if err != nil {
		return 0, 0, err
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, tempPrefix) {
			removedWhenAbandoned(filepath.Join(t.dir, name), staleTempAge)
			continue
		}
		if name != t.name && removedWhenAbandoned(filepath.Join(t.dir, name), 0) {
			continue
		}
		length++
		if name == t.name {
			position = length
		}
	}
	if position == 0 {
		return 0, 0, fmt.Errorf("own ticket %s is missing from the queue", t.name)
	}
	return position, length, nil
}

func removedWhenAbandoned(path string, minAge time.Duration) bool {
	peer, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = peer.Close() }()
	if info, err := peer.Stat(); err != nil || time.Since(info.ModTime()) < minAge {
		return false
	}
	if flock(int(peer.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return false
	}
	_ = os.Remove(path)
	return true
}
