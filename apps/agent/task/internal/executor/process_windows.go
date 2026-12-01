//go:build windows

package executor

import (
	"os/exec"
	"strconv"
	"time"
)

func prepareProcess(*exec.Cmd) {}

// reapProcessGroup 在 Windows 上不做事：主进程退出后无法再按进程树找到它的后台子进程（需要 Job Object）。
// 输出管道仍按 WaitDelay 关闭，不会占住执行槽位。
func reapProcessGroup(*exec.Cmd) {}

func terminateProcess(cmd *exec.Cmd, done <-chan error, _ time.Duration) error {
	if cmd.Process != nil {
		_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
		_ = cmd.Process.Kill()
	}
	return <-done
}
