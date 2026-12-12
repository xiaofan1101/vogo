//go:build !windows

package executor

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func shellCommand(script string, killGrace time.Duration) *exec.Cmd {
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.WaitDelay = killGrace
	prepareProcess(cmd)
	return cmd
}

// 修复前主进程退出后，留在后台、继承了输出管道的子进程让 Wait 一直等到管道关闭：这个执行槽位被占住，
// 结果迟迟不上报。现在等管道最多 KillGrace，主进程退出后再清理整个进程组。
func TestBackgroundChildDoesNotHoldTheSlotAfterTheScriptExits(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	cmd := shellCommand("sleep 30 & echo $! > "+pidFile+"; exit 0", 100*time.Millisecond)
	cmd.Stdout = &strings.Builder{}
	done := make(chan Result, 1)
	go func() { done <- runProcess(context.Background(), cmd, 100*time.Millisecond) }()
	var result Result
	select {
	case result = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a background child holding the output pipe must not block the task after the script exits")
	}
	if result.Error != "" || result.ExitCode != 0 {
		t.Fatalf("the script exited normally, got %#v", result)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatal("the leftover background child must be killed with the task's process group")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestTimeoutKillsTheWholeProcessGroup(t *testing.T) {
	cmd := shellCommand("trap '' TERM; sleep 10 & wait", 50*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	started := time.Now()
	result := runProcess(ctx, cmd, 50*time.Millisecond)
	if time.Since(started) > 2*time.Second {
		t.Fatalf("process group was not terminated promptly: %s", time.Since(started))
	}
	if result.Error == "" || !result.Retryable {
		t.Fatalf("expected a cancelled, retryable result: %#v", result)
	}
}
