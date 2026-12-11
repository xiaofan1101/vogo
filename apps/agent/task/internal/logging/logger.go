package logging

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
)

// Logger adapts the shared Agent logging contract to GoFrame glog. Errors stay
// in structured fields as their message for troubleshooting; callers remain
// responsible for never passing secrets as fields.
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
			result[key] = fieldValue(args[index+1])
		} else {
			result[key] = nil
		}
	}
	return result
}

// fieldValue 把错误换成它的文字：glog 按 JSON 写字段，多数错误类型没有导出字段，会写成 {}。
func fieldValue(value any) any {
	if err, ok := value.(error); ok && err != nil {
		return err.Error()
	}
	return value
}
