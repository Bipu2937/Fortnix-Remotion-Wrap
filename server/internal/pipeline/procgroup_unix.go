//go:build unix

package pipeline

import (
	"os/exec"
	"syscall"
)

// ownGroup starts the command in its own process group and, when its context ends,
// kills the whole group. The renderer can be a wrapper (Termux runs node inside
// proot), so killing only the direct child would leave node and Chrome running.
func ownGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
