//go:build linux

package termtest

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	tiocGptn   = 0x80045430
	tiocSptlck = 0x40045431
)

func ioctl(fd, req, arg uintptr) error {
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, arg); errno != 0 {
		return fmt.Errorf("ioctl %#x: %w", req, errno)
	}
	return nil
}

func unlockSlave(master *os.File) (string, error) {
	var unlock int32
	var num uint32
	for _, step := range []struct {
		req  uintptr
		arg  uintptr
		what string
	}{
		{tiocSptlck, uintptr(unsafe.Pointer(&unlock)), "unlock pty"},
		{tiocGptn, uintptr(unsafe.Pointer(&num)), "pty number"},
	} {
		if err := ioctl(master.Fd(), step.req, step.arg); err != nil {
			return "", fmt.Errorf("%s: %w", step.what, err)
		}
	}
	return fmt.Sprintf("/dev/pts/%d", num), nil
}
