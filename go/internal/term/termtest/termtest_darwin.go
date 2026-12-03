//go:build darwin

package termtest

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const (
	tiocPtyGrant = 0x20007454
	tiocPtyUnlk  = 0x20007452
	tiocPtyGname = 0x40807453
)

func ioctl(fd, req, arg uintptr) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg); errno != 0 {
		return fmt.Errorf("ioctl %#x: %w", req, errno)
	}
	return nil
}

func unlockSlave(master *os.File) (string, error) {
	var name [128]byte
	for _, step := range []struct {
		req, arg uintptr
	}{
		{tiocPtyGrant, 0},
		{tiocPtyUnlk, 0},
		{tiocPtyGname, uintptr(unsafe.Pointer(&name[0]))},
	} {
		if err := ioctl(master.Fd(), step.req, step.arg); err != nil {
			return "", err
		}
	}
	return strings.SplitN(string(name[:]), "\x00", 2)[0], nil
}
