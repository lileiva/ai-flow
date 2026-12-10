//go:build unix

package runner

import (
	"os/exec"
	"syscall"
)

// killGroupOnCancel starts the check in its own process group and kills the
// whole group on cancellation, so children the check started (a shell's
// background jobs) die with it instead of holding its output pipes open.
func killGroupOnCancel(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
