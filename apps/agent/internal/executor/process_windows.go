//go:build windows

package executor

import (
	"os/exec"
	"strconv"
	"time"
)

func prepareProcess(*exec.Cmd) {}

func terminateProcess(cmd *exec.Cmd, done <-chan error, _ time.Duration) error {
	if cmd.Process != nil {
		_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
		_ = cmd.Process.Kill()
	}
	return <-done
}
