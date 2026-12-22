// Package logging defines the small logging contract shared by Agent clients
// and concrete Agent implementations. Subpackage gflog holds
// the GoFrame-backed implementation; tests can keep using slog.Logger.
package logging

import (
	"log/slog"
	"strings"
)

// maxIdentifierBytes 是写进日志的外来编号和名称的长度上限。
const maxIdentifierBytes = 128

type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

func Default() Logger {
	return slog.Default()
}

// Bounded 截短从线路上收到的编号或名称，避免异常的长值撑大日志。
func Bounded(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > maxIdentifierBytes {
		return value[:maxIdentifierBytes] + "..."
	}
	return value
}
