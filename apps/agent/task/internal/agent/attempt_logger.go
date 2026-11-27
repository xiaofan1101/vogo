package agent

import (
	"sync"
	"time"

	"vogo-task-agent/internal/protocol"
)

// attemptLogCoalesceWindow is how long output shorter than a full chunk waits
// for more output before it is spooled as one chunk. Line-buffered tasks write
// one line per call; spooling each call as its own chunk would charge the
// Server's fixed per-chunk overhead (protocol.AttemptLogChunkOverheadBytes) on
// every line, so an 80-byte-per-line task would exhaust the attempt budget
// after about 2.5 MB of text. 200ms keeps live logs responsive.
const attemptLogCoalesceWindow = 200 * time.Millisecond

// attemptLogger coalesces one attempt's output into protocol log chunks: a
// full LogChunkBytes chunk is spooled as soon as it is available, and a shorter
// remainder is spooled when the coalescing window expires, the stream changes,
// or Close is called after the handler returns. Only chunks that reached the
// local spool are charged to the attempt's log budget.
type attemptLogger struct {
	manager *Manager
	running *runningAttempt

	mu            sync.Mutex
	pending       []byte
	pendingStream string
	flushTimer    *time.Timer
	closed        bool
}

func (l *attemptLogger) Write(stream string, data []byte) error {
	content := normalizeProtocolText(string(data))
	if content == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.budgetExhausted() {
		return nil
	}
	if len(l.pending) > 0 && stream != l.pendingStream {
		l.flushLocked()
	}
	l.pendingStream = stream
	l.pending = append(l.pending, content...)
	if l.closed {
		l.flushLocked()
		return nil
	}
	if len(l.pending) >= l.manager.options.LogChunkBytes {
		tail := l.spoolChunksLocked(stream, string(l.pending), true)
		l.pending = append(l.pending[:0], tail...)
	}
	if len(l.pending) == 0 {
		l.stopFlushTimerLocked()
	} else if l.flushTimer == nil {
		l.flushTimer = time.AfterFunc(attemptLogCoalesceWindow, l.Flush)
	}
	return nil
}

// Flush spools output that is still waiting for the coalescing window.
func (l *attemptLogger) Flush() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.flushLocked()
}

// Close spools the remaining output after the handler returns; later writes
// are spooled immediately instead of waiting for a window.
func (l *attemptLogger) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.flushLocked()
	l.closed = true
}

func (l *attemptLogger) flushLocked() {
	l.stopFlushTimerLocked()
	if len(l.pending) == 0 {
		return
	}
	content := string(l.pending)
	l.pending = l.pending[:0]
	l.spoolChunksLocked(l.pendingStream, content, false)
}

func (l *attemptLogger) stopFlushTimerLocked() {
	if l.flushTimer != nil {
		l.flushTimer.Stop()
		l.flushTimer = nil
	}
}

// spoolChunksLocked spools content in chunks of at most LogChunkBytes and
// returns what was not spooled: with keepPartial, a trailing piece shorter
// than a full chunk is left for the next coalescing round. Once the attempt
// crosses the Server's log budget the rest of the content is dropped.
func (l *attemptLogger) spoolChunksLocked(stream, content string, keepPartial bool) string {
	chunkBytes := l.manager.options.LogChunkBytes
	for len(content) > 0 && (!keepPartial || len(content) >= chunkBytes) {
		if l.budgetExhausted() {
			return ""
		}
		// Avoid cutting a valid UTF-8 rune at the chunk boundary. The Server
		// limit is byte-based, so move only the incomplete suffix to the next
		// chunk rather than allowing JSON to replace it during marshal.
		size := validUTF8PrefixEnd(content, chunkBytes)
		l.spoolChunk(stream, content[:size])
		content = content[size:]
	}
	return content
}

func (l *attemptLogger) spoolChunk(stream, content string) {
	seq := l.running.lastLogSeq.Add(1)
	_, err := l.manager.spool.Enqueue(protocol.LogChunk{
		ExecutionID: l.running.spec.ExecutionID, JobID: l.running.spec.JobID, ShardID: l.running.spec.ShardID, AttemptID: l.running.spec.AttemptID,
		LeaseToken: l.running.spec.LeaseToken,
		Seq:        seq, Stream: stream, Content: content, CreatedAt: time.Now(),
	})
	if err != nil {
		l.manager.logger.Warn("write local log spool failed", "attemptId", l.running.spec.AttemptID, "error", err)
	} else {
		// A chunk that never reached the spool is never uploaded, so the Server
		// never charges it either; charging it here would stop uploads early.
		l.running.logBytes.Add(int64(len(content)) + protocol.AttemptLogChunkOverheadBytes)
	}
	l.manager.reportDroppedLogs()
}

// budgetExhausted reports whether the attempt has crossed the Server's log
// budget. The Agent uploads up to the chunk that crosses it (the Server records
// one truncation notice for that chunk) and drops later output.
func (l *attemptLogger) budgetExhausted() bool {
	if l.running.logBytes.Load() <= protocol.MaxAttemptLogBytes {
		return false
	}
	if l.running.logTruncated.CompareAndSwap(false, true) {
		l.manager.logger.Warn("attempt log limit reached; later output is not uploaded",
			"attemptId", l.running.spec.AttemptID, "limitBytes", protocol.MaxAttemptLogBytes)
	}
	return true
}
