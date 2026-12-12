//go:build !windows

package cli

import (
	"os"
	"os/exec"
	"syscall"
	"time"
)

func cancelWorkflowTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGINT); err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		// Let our worker remove unfinished preparation files, then stop any unresponsive descendants.
		time.Sleep(200 * time.Millisecond)
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if err == syscall.ESRCH {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = time.Second
}
