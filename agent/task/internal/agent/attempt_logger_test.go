package agent

import (
	"os"
	"strings"
	"testing"
	"time"

	"vogo-task-agent/internal/executor"
	"vogo-task-agent/internal/protocol"
)

func newTestAttemptLogger(t *testing.T, configure func(*Options)) (*Manager, *runningAttempt, *attemptLogger) {
	t.Helper()
	options := testOptions(t, newFakeAPI(protocol.TaskSpec{}), executor.NewEmptyRegistry())
	if configure != nil {
		configure(&options)
	}
	manager, err := NewManager(options)
	if err != nil {
		t.Fatal(err)
	}
	running := &runningAttempt{spec: protocol.TaskSpec{AttemptID: "attempt-a"}}
	return manager, running, &attemptLogger{manager: manager, running: running}
}

func spooledChunks(t *testing.T, manager *Manager) []protocol.LogChunk {
	t.Helper()
	entries, err := manager.spool.Batch(1 << 20)
	if err != nil {
		t.Fatal(err)
	}
	chunks := make([]protocol.LogChunk, 0, len(entries))
	for _, entry := range entries {
		chunks = append(chunks, entry.Chunk)
	}
	return chunks
}

// 修复前每次 Write 都生成一块并计 256 字节开销：每行 80 字节的任务约 3 万行就越过 10 MiB 预算，实际正文只有约 2.5 MB。
// 修复后先合并写入，攒满一块或等过合并窗口才生成日志块。
func TestAttemptLoggerCoalescesLineWritesWithinBudget(t *testing.T) {
	manager, running, logger := newTestAttemptLogger(t, func(options *Options) {
		options.LogChunkBytes = 32 * 1024
		options.SpoolMaxBytes = 64 * 1024 * 1024
	})
	line := []byte(strings.Repeat("x", 79) + "\n")
	const lines = 100_000
	for range lines {
		if err := logger.Write(protocol.StreamStdout, line); err != nil {
			t.Fatal(err)
		}
	}
	logger.Close()
	if running.logTruncated.Load() || running.logBytes.Load() > protocol.MaxAttemptLogBytes {
		t.Fatalf("%d lines of %d bytes exhausted the attempt log budget: charged %d bytes", lines, len(line), running.logBytes.Load())
	}
	total := 0
	for _, chunk := range spooledChunks(t, manager) {
		total += len(chunk.Content)
	}
	if total != lines*len(line) {
		t.Fatalf("spooled %d log bytes, want all %d", total, lines*len(line))
	}
}

// 修复前先累加预算再写本地队列：写队列失败的块也占预算，Agent 提前停止上传，而 Server 没收到越过上限的块、不会留下截断提示。
func TestAttemptLoggerChargesOnlySpooledChunks(t *testing.T) {
	manager, running, logger := newTestAttemptLogger(t, nil)
	if err := os.RemoveAll(manager.options.SpoolDir); err != nil {
		t.Fatal(err)
	}
	if err := logger.Write(protocol.StreamStdout, []byte("lost while the spool is unavailable")); err != nil {
		t.Fatal(err)
	}
	logger.Close()
	if charged := running.logBytes.Load(); charged != 0 {
		t.Fatalf("a chunk that never reached the spool charged %d bytes", charged)
	}
	if err := os.MkdirAll(manager.options.SpoolDir, 0o700); err != nil {
		t.Fatal(err)
	}
	const content = "spooled after recovery"
	if err := logger.Write(protocol.StreamStdout, []byte(content)); err != nil {
		t.Fatal(err)
	}
	if want := int64(len(content)) + protocol.AttemptLogChunkOverheadBytes; running.logBytes.Load() != want {
		t.Fatalf("spooled chunk charged %d bytes, want %d", running.logBytes.Load(), want)
	}
}

// 合并窗口内没有新输出时，缓冲的输出按窗口写入本地队列，不必等任务结束。
func TestAttemptLoggerFlushesPendingOutputAfterWindow(t *testing.T) {
	manager, _, logger := newTestAttemptLogger(t, nil)
	defer logger.Close()
	if err := logger.Write(protocol.StreamStdout, []byte("partial line")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * attemptLogCoalesceWindow)
	for time.Now().Before(deadline) {
		if chunks := spooledChunks(t, manager); len(chunks) > 0 {
			if len(chunks) != 1 || chunks[0].Content != "partial line" {
				t.Fatalf("window flush spooled %#v", chunks)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("pending output was not spooled after the coalescing window")
}

// 换流时先生成之前缓冲的块，stdout 与 stderr 交错输出的顺序不变。
func TestAttemptLoggerKeepsStreamOrderWhenCoalescing(t *testing.T) {
	manager, _, logger := newTestAttemptLogger(t, nil)
	for _, write := range []struct{ stream, content string }{
		{protocol.StreamStdout, "a1"}, {protocol.StreamStdout, "a2"}, {protocol.StreamStderr, "b"}, {protocol.StreamStdout, "c"},
	} {
		if err := logger.Write(write.stream, []byte(write.content)); err != nil {
			t.Fatal(err)
		}
	}
	logger.Close()
	got := make([]string, 0, 3)
	for _, chunk := range spooledChunks(t, manager) {
		got = append(got, chunk.Stream+":"+chunk.Content)
	}
	want := []string{protocol.StreamStdout + ":a1a2", protocol.StreamStderr + ":b", protocol.StreamStdout + ":c"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("coalesced chunks = %v, want %v", got, want)
	}
}
