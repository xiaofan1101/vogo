package executor

import (
	"bytes"
	"errors"
	"os/exec"
	"sync"
)

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

type streamWriter struct {
	stream string
	logger Logger
	output *boundedBuffer
}

func (w *streamWriter) Write(data []byte) (int, error) {
	w.output.Write(data)
	if w.logger != nil {
		_ = w.logger.Write(w.stream, data)
	}
	return len(data), nil
}

type boundedBuffer struct {
	mu        sync.Mutex
	buffer    bytes.Buffer
	max       int
	truncated bool
}

func newBoundedBuffer(max int) *boundedBuffer { return &boundedBuffer{max: max} }

func (b *boundedBuffer) Write(data []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	remaining := b.max - b.buffer.Len()
	if remaining <= 0 {
		b.truncated = true
		return
	}
	if len(data) > remaining {
		data = data[:remaining]
		b.truncated = true
	}
	_, _ = b.buffer.Write(data)
}

func (b *boundedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

func (b *boundedBuffer) Truncated() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.truncated
}
