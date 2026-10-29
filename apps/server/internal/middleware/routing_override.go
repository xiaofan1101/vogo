package middleware

import (
	"net/http"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
)

// RejectRoutingOverride 拒绝带 X-Url-Path 请求头的请求。GoFrame 选路由时优先使用这个头，而权限、维护、
// 请求体上限等中间件按 URL 路径判断；放行就能请求一个免检地址、实际执行另一个接口。本项目不使用这个功能。
func RejectRoutingOverride(r *ghttp.Request) {
	if r.Header.Get(ghttp.HeaderXUrlPath) != "" {
		r.Response.Status = http.StatusBadRequest
		r.SetError(gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "不支持 X-Url-Path 请求头"))
		return
	}
	r.Middleware.Next()
}
