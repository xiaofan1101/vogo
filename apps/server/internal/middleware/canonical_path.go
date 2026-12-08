package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
)

// RejectNonCanonicalPath 拒绝不规范的请求路径（HTTP 400）：连续斜杠（含开头的 //）、. 或 .. 段（含编码形式 %2e）、
// 编码的斜杠 %2F、反斜杠（原样或 %5C）。它注册在 CORS 之后、其余按路径判断的中间件之前：CORS 对这类路径无论怎样判断，
// 都只影响响应头（预检本来就在 CORS 结束），实际请求随后在这里被拒绝；放在 CORS 之后，跨域调用方才能读到 400 的原因。
//
// GoFrame 选路由前会合并连续斜杠，有编码斜杠时按原始路径匹配；而开放接口门禁、CORS 的 SAML 特判、操作日志等按 r.URL.Path
// 判断前缀。两者不一致时，//api/... 能命中 /api 路由却跳过 HasPrefix("/api/") 的检查。选择直接拒绝而不是规范化后再路由：
//   - 路由在中间件之前就已选定，中间件里改写路径不会改变已经选中的处理器；
//   - 浏览器、Axios 和 Apollo 等客户端不会发出这类路径，拒绝不影响正常调用；
//   - 不同反向代理对 . 段和编码斜杠的处理各不相同，拒绝后各层看到的都是同一个路径，不会出现“代理看到的”和“应用看到的”不一致。
//
// 放行的路径里斜杠不能编码，r.URL.Path 与 GoFrame 匹配用的路径分段完全一致，只可能在段内的百分号编码上不同：
// 路由模板里的每个静态段在 r.URL.Path 里原样出现，各前缀检查看到的与路由匹配的是同一路径。
func RejectNonCanonicalPath(r *ghttp.Request) {
	if canonicalRequestPath(r.URL.Path, r.URL.RawPath) {
		r.Middleware.Next()
		return
	}
	r.Response.Status = http.StatusBadRequest
	r.Response.WriteJson(JsonResponse{
		Code:      consts.CodeParamInvalid,
		Reason:    "common.non_canonical_path",
		Message:   i18n.T(r.GetCtx(), "common.non_canonical_path", nil),
		Timestamp: time.Now().UnixMilli(),
		TraceId:   responseTraceId(r),
	})
	r.ExitAll()
}

// canonicalRequestPath 判断请求路径是否规范：path 是解码后的路径，rawPath 是与默认编码不同时客户端发送的原始路径。
// 末尾的空段允许（GoFrame 在进入中间件前已去掉 r.URL.Path 末尾的斜杠，路由匹配也忽略它），其他位置不允许空段。
func canonicalRequestPath(path, rawPath string) bool {
	if !strings.HasPrefix(path, "/") || strings.Contains(path, `\`) {
		return false
	}
	lowerRaw := strings.ToLower(rawPath)
	if strings.Contains(lowerRaw, "%2f") || strings.Contains(lowerRaw, "%5c") {
		return false
	}
	segments := strings.Split(path[1:], "/")
	for i, segment := range segments {
		switch segment {
		case ".", "..":
			return false
		case "":
			if i != len(segments)-1 {
				return false
			}
		}
	}
	return true
}
