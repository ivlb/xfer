//go:build !windows

package cli

import (
	"os"
	"syscall"
)

func openUploadSource(path string) (*os.File, error) {
	// A regular file can become a FIFO after stat; nonblocking open keeps cancellation responsive.
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}
