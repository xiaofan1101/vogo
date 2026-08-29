package logging

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
)

// Logger adapts the shared Agent logging contract to GoFrame glog. Original
// errors stay in structured fields for server-side troubleshooting; callers
// remain responsible for never passing secrets as fields.
type Logger struct {
	ctx context.Context
}

func New(ctx context.Context) *Logger {
	if ctx == nil {
		ctx = context.Background()
	}
	return &Logger{ctx: ctx}
}

func (l *Logger) Debug(msg string, args ...any) {
	g.Log().Debug(l.ctx, msg, fields(args))
}

func (l *Logger) Info(msg string, args ...any) {
	g.Log().Info(l.ctx, msg, fields(args))
}

func (l *Logger) Warn(msg string, args ...any) {
	g.Log().Warning(l.ctx, msg, fields(args))
}

func (l *Logger) Error(msg string, args ...any) {
	g.Log().Error(l.ctx, msg, fields(args))
}

func fields(args []any) g.Map {
	result := make(g.Map, (len(args)+1)/2)
	for index := 0; index < len(args); index += 2 {
		key, ok := args[index].(string)
		if !ok || key == "" {
			key = "field"
		}
		if index+1 < len(args) {
			result[key] = args[index+1]
		} else {
			result[key] = nil
		}
	}
	return result
}
