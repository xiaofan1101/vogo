package bizctx

import (
	"context"
)

type contextKey struct{}

// Values contains request-scoped data that business services may consume
// without depending on the HTTP transport implementation.
type Values struct {
	TenantID                string
	PasswordChangeRequestID int64 // 后台会话签发时绑定的改密要求编号。
	UserID                  int64
	Username                string
	TraceID                 string
	ClientIP                string
	UserAgent               string
	Host                    string
	// DeviceID 是浏览器首次登录时生成并保存在本地的随机设备标识（X-Device-Id），只用于识别新设备登录。
	DeviceID string
	// Language 是按 Accept-Language 判定的界面语言（zh-CN 或 en-US），后端产生的文字按它翻译；为空时用默认语言。
	Language string
	// WriteRequest 表示这次请求会改租户的数据：租户在维护中时要拒绝。GET、HEAD 和登录、退出这类接口为 false，
	// 由中间件 BusinessContext 按路由判断；后台任务没有请求，始终为 false（后台任务自己跳过维护中的租户）。
	WriteRequest bool
}

func WithValues(ctx context.Context, values Values) context.Context {
	current := Current(ctx)
	if values.TenantID != "" {
		current.TenantID = values.TenantID
	}
	if values.UserID != 0 {
		current.UserID = values.UserID
	}
	if values.PasswordChangeRequestID != 0 {
		current.PasswordChangeRequestID = values.PasswordChangeRequestID
	}
	if values.Username != "" {
		current.Username = values.Username
	}
	if values.TraceID != "" {
		current.TraceID = values.TraceID
	}
	if values.ClientIP != "" {
		current.ClientIP = values.ClientIP
	}
	if values.UserAgent != "" {
		current.UserAgent = values.UserAgent
	}
	if values.Host != "" {
		current.Host = values.Host
	}
	if values.DeviceID != "" {
		current.DeviceID = values.DeviceID
	}
	if values.Language != "" {
		current.Language = values.Language
	}
	if values.WriteRequest {
		current.WriteRequest = true
	}
	return context.WithValue(ctx, contextKey{}, current)
}

func Current(ctx context.Context) Values {
	if stored, ok := ctx.Value(contextKey{}).(Values); ok {
		return stored
	}
	return Values{}
}

func TenantID(ctx context.Context) string { return Current(ctx).TenantID }

func UserID(ctx context.Context) int64 { return Current(ctx).UserID }

func Username(ctx context.Context) string { return Current(ctx).Username }

func TraceID(ctx context.Context) string { return Current(ctx).TraceID }

func ClientIP(ctx context.Context) string { return Current(ctx).ClientIP }

func UserAgent(ctx context.Context) string { return Current(ctx).UserAgent }

func Host(ctx context.Context) string { return Current(ctx).Host }

func DeviceID(ctx context.Context) string { return Current(ctx).DeviceID }

func Language(ctx context.Context) string { return Current(ctx).Language }

func WriteRequest(ctx context.Context) bool { return Current(ctx).WriteRequest }

// RequiresPasswordChange 只匹配本次登录绑定的要求。撤销后重新要求时，旧会话的编号不会匹配。
func (v Values) RequiresPasswordChange(requestID int64) bool {
	return requestID != 0 && requestID == v.PasswordChangeRequestID
}
