package logging

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
)

// 修复前错误值按 JSON 写进日志，errors.New 之类没有导出字段的错误都成了 {}，看不到原因。
func TestErrorFieldsAreLoggedWithTheirMessage(t *testing.T) {
	var output bytes.Buffer
	logger := g.Log()
	previous := logger.GetWriter()
	logger.SetWriter(&output)
	t.Cleanup(func() { logger.SetWriter(previous) })

	New(context.Background()).Warn("agent poll failed", "error", fmt.Errorf("poll: %w", errors.New("connection refused")))

	if !strings.Contains(output.String(), "poll: connection refused") {
		t.Fatalf("the log line must carry the error message, got %q", output.String())
	}
}
