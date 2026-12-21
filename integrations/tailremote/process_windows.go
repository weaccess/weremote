package tailremote

import "os/exec"

const executable = "probe.exe"

// Normal shutdown uses Probe.Close. The native process also has its own
// 65-second upper bound in case the foreground agent is forcibly killed.
func configureProcess(*exec.Cmd) {}
