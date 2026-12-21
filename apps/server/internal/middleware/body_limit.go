package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	systemconfig "vogo/internal/service/system/config"
	systemcsvio "vogo/internal/service/system/csvio"
)

// multipartOverheadBytes 是上传请求里文件以外的表单字段和分隔符的余量。
const multipartOverheadBytes = 1 << 20

// uploadRoutes 的请求体上限跟随平台上传上限。
var uploadRoutes = map[string]bool{
	"POST /admin/attachment/upload":    true,
	"POST /admin/gallery/create":       true,
	"POST /admin/member/avatar/upload": true,
	"POST /admin/user/avatar/upload":   true,
}

// csvImportRoutes 在平台上传上限内另受 CSV 导入上限限制。
var csvImportRoutes = map[string]bool{
	"POST /admin/user/import":   true,
	"POST /admin/member/import": true,
}

// chunkUploadRoutes 是大文件分片上传的分片接口：每片大小固定，请求体上限是一片加表单余量，不跟随上传大小上限。
var chunkUploadRoutes = map[string]bool{
	"POST /admin/attachment/chunk/upload": true,
}

// RequestBodyLimit 按系统配置限制请求体大小，取代框架固定的上限。声明了长度的请求超限时直接拒绝；
// 分块传输的请求在读取超过上限时中断，读取方报出的错误换成同样的超限提示。
func RequestBodyLimit(limits func(context.Context) systemconfig.BodyLimits) ghttp.HandlerFunc {
	return func(r *ghttp.Request) {
		current := limits(r.GetCtx())
		limit, allowed := current.RequestBytes, current.RequestBytes
		route := strings.ToUpper(r.Method) + " " + normalizePermissionPath(r.URL.Path)
		switch {
		case chunkUploadRoutes[route]:
			limit, allowed = consts.AttachmentChunkBytes, consts.AttachmentChunkBytes+multipartOverheadBytes
		case csvImportRoutes[route]:
			limit = min(current.UploadBytes, systemcsvio.MaxCSVImportBytes)
			allowed = limit + multipartOverheadBytes
		case uploadRoutes[route]:
			limit, allowed = current.UploadBytes, current.UploadBytes+multipartOverheadBytes
		}
		if limit <= 0 {
			r.Middleware.Next()
			return
		}
		if r.ContentLength > allowed {
			rejectBodyTooLarge(r, limit)
			return
		}
		r.Request.Body = http.MaxBytesReader(r.Response.Writer, r.Request.Body, allowed)
		r.Middleware.Next()
		var tooLarge *http.MaxBytesError
		if errors.As(r.GetError(), &tooLarge) {
			rejectBodyTooLarge(r, limit)
		}
	}
}

func rejectBodyTooLarge(r *ghttp.Request, limit int64) {
	r.SetError(inputerror.New(consts.CodeBodyTooLarge, "validation.body_too_large", i18n.Params{"max": limit >> 20}))
}
