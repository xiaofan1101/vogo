package middleware

import (
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/requestorigin"
)

// maxUserAgentChars 是业务上下文保留的 User-Agent 字符数，与 sys_log.user_agent 的 varchar(512) 一致；
// 操作日志、登录日志、在线会话都从业务上下文取 User-Agent。
const maxUserAgentChars = 512

// BusinessContext copies transport metadata into the standard context used by
// business services. Authentication and tenant resolution enrich it later.
func BusinessContext(r *ghttp.Request) {
	r.SetCtx(requestorigin.WithRequestScheme(r.GetCtx(), RequestScheme(r.Request)))
	syncBusinessContext(r, businessContextValues(r))
	r.Middleware.Next()
}

func businessContextValues(r *ghttp.Request) bizctx.Values {
	return bizctx.Values{
		TraceID:   strings.TrimSpace(r.GetCtxVar(consts.CtxKeyTraceId).String()),
		ClientIP:  clientIPResolver.Load().Resolve(r.Request),
		UserAgent: truncateUserAgent(strings.TrimSpace(r.UserAgent())),
		Host:      strings.TrimSpace(r.Host),
		DeviceID:  deviceIDFromHeader(r.Header.Get(deviceIDHeader)),
		Language:  string(i18n.ParseAcceptLanguage(r.Header.Get("Accept-Language"))),
		// 租户维护期间要拒绝的写请求（见 restore_guard.go），在读租户信息的地方拒绝。
		WriteRequest: isRestoreWriteRequest(r),
	}
}

// deviceIDHeader 是浏览器随请求带上的设备标识；格式不对时当作没有，不影响请求。
const deviceIDHeader = "X-Device-Id"

var deviceIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

func deviceIDFromHeader(value string) string {
	value = strings.TrimSpace(value)
	if !deviceIDPattern.MatchString(value) {
		return ""
	}
	return value
}

// truncateUserAgent 保留 User-Agent 的前 maxUserAgentChars 个字符，按字符截断不会切开多字节字符。请求头可以有任意字节，
// PostgreSQL 不收非法的 UTF-8，先去掉，否则操作日志和登录日志写不进去。
func truncateUserAgent(value string) string {
	value = strings.ToValidUTF8(value, "")
	if len(value) <= maxUserAgentChars { // 字节数不超过上限时字符数也不超过，常见请求不必转换
		return value
	}
	runes := []rune(value)
	if len(runes) <= maxUserAgentChars {
		return value
	}
	return string(runes[:maxUserAgentChars])
}

func syncBusinessContext(r *ghttp.Request, values bizctx.Values) {
	r.SetCtx(bizctx.WithValues(r.GetCtx(), values))
}
