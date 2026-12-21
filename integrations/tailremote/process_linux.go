package tailremote

import (
	"os/exec"
	"syscall"
)

const executable = "probe"

func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
