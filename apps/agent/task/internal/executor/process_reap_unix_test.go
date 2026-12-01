//go:build !windows

package executor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"vogo-task-agent/internal/protocol"
)

// 修复前主进程退出后，留在后台、继承了输出管道的子进程让 Wait 一直等到管道关闭：这个执行槽位被占住，
// 结果迟迟不上报（脚本用 setsid 脱离进程组时，超时和取消也杀不到它，槽位永久泄漏）。
// 现在等管道最多 KillGrace，主进程退出后再清理整个进程组。
func TestBackgroundChildDoesNotHoldTheSlotAfterTheScriptExits(t *testing.T) {
	workspace := t.TempDir()
	pidFile := filepath.Join(workspace, "child.pid")
	handler := NewScriptHandler("shell", CommandOptions{MaxOutputBytes: 1024, KillGrace: 100 * time.Millisecond, WorkspaceRoot: workspace})
	payload, _ := json.Marshal(ScriptPayload{Script: "sleep 30 & echo $! > " + pidFile + "; exit 0"})
	done := make(chan Result, 1)
	go func() {
		done <- handler.Run(context.Background(), protocol.TaskSpec{Payload: payload}, DiscardLogger{})
	}()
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
