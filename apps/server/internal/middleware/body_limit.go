package middleware

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	systemconfig "vogo/internal/service/system/config"
)

// uploadRoutes 是接收文件的接口，请求体上限跟随上传大小上限；其他接口用接口请求大小上限。
var uploadRoutes = map[string]bool{
	"POST /admin/attachment/upload":    true,
	"POST /admin/user/import":          true,
	"POST /admin/member/avatar/upload": true,
	"POST /admin/member/import":        true,
}

// RequestBodyLimit 按系统配置限制请求体大小，取代框架固定的上限。声明了长度的请求超限时直接拒绝，
// 分块传输的请求在读取超过上限时中断。
func RequestBodyLimit(limits func(context.Context) systemconfig.BodyLimits) ghttp.HandlerFunc {
	return func(r *ghttp.Request) {
		current := limits(r.GetCtx())
		limit := current.RequestBytes
		if uploadRoutes[strings.ToUpper(r.Method)+" "+normalizePermissionPath(r.URL.Path)] {
			limit = current.UploadBytes
		}
		if limit <= 0 {
			r.Middleware.Next()
			return
		}
		if r.ContentLength > limit {
			r.Response.Status = http.StatusRequestEntityTooLarge
			r.SetError(gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "请求内容超过 "+strconv.FormatInt(limit>>20, 10)+" MB 上限"))
			return
		}
		r.Request.Body = http.MaxBytesReader(r.Response.Writer, r.Request.Body, limit)
		r.Middleware.Next()
	}
}
