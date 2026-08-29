// Package logging defines the small logging contract shared by Agent clients
// and concrete Agent implementations. Task Agent supplies a GoFrame-backed
// implementation while library users and tests can keep using slog.Logger.
package logging

import "log/slog"

type Logger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

func Default() Logger {
	return slog.Default()
}
