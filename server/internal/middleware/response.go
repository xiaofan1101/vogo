package middleware

import (
	"context"
	"encoding/json"
	"mime"
	"net/http"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/portalread"
	"vogo/internal/library/safelog"
)

// internalErrorKey 是内部错误给调用方的通用提示；原始错误只写服务器日志。
const internalErrorKey = "common.internal_error"

// JsonResponse 统一响应结构。出错时 Message 是按请求语言渲染的提示，Reason 是提示的编码（见 internal/library/i18n），
// 调用方需要按错误分支处理时认 Reason；提示是数据（如管理员填写的维护提示）时 Reason 为空。
type JsonResponse struct {
	Code      int         `json:"code"`
	Reason    string      `json:"reason,omitempty"`
	Data      interface{} `json:"data"`
	Message   string      `json:"message"`
	Timestamp int64       `json:"timestamp"`
	TraceId   string      `json:"traceId"`
}

// ResponseHandler 统一响应包装中间件
func ResponseHandler(r *ghttp.Request) {
	defer finishOperationLog(r)
	r.Middleware.Next()

	if err := r.GetError(); err != nil {
		code, reason, msg, status := secureErrorResponse(r.GetCtx(), err)
		logRequestError(r, err, status)
		// A flushed response cannot be replaced safely. Buffered content has not
		// reached the client yet, so discard it before writing the safe envelope.
		if r.Response.BytesWritten() > 0 {
			return
		}
		resetBufferedErrorResponse(r)
		if status == http.StatusTooManyRequests && r.Response.Header().Get("Retry-After") == "" {
			// 即时并发上限没有固定窗口，客户端可在短暂退避后重试。
			r.Response.Header().Set("Retry-After", "1")
		}
		r.Response.Status = status
		r.Response.WriteJson(JsonResponse{
			Code:      code,
			Reason:    reason,
			Message:   msg,
			Data:      nil,
			Timestamp: time.Now().UnixMilli(),
			TraceId:   responseTraceId(r),
		})
		if isFloodRejection(err, status) {
			// 响应已经写好。不清掉的话，框架会为每个被拒绝的请求再打一条带堆栈的错误日志，被刷时几秒就是几百 MB。
			r.SetError(nil)
		}
		return
	}

	// 已经有自定义响应内容，或明确要求无正文时，不再包装。
	if shouldSkipResponseBody(
		r.Response.Status,
		r.Response.BufferLength(),
		r.Response.BytesWritten(),
		r.Response.Header().Get("Content-Type"),
	) {
		return
	}

	var (
		code = 0
		msg  = "success"
		data = r.GetHandlerResponse()
	)

	if statusCode, statusMsg, ok := responseForUnhandledHttpStatus(r.Response.Status); ok {
		code = statusCode
		msg = statusMsg
		data = nil
	}

	if policy, _, ok := fieldpolicy.Current(r.GetCtx()); ok && code == 0 {
		key := r.Method + " " + normalizePermissionPath(r.URL.Path)
		route, registered := fieldpolicy.Catalog.Routes[key]
		if key == "GET /admin/deleted-data/list" {
			route = fieldpolicy.DeletedRoute(r.Get("resource").String())
			registered = true
		}
		if registered {
			filtered, err := fieldpolicy.Redact(policy, route, data)
			if err != nil {
				r.SetError(err)
				r.Response.WriteStatus(http.StatusInternalServerError)
				return
			}
			data = filtered
		}
	}

	// 获取 traceId
	traceId := responseTraceId(r)

	r.Response.WriteJson(JsonResponse{
		Code:      code,
		Message:   msg,
		Data:      localizeSeedData(r.GetCtx(), data),
		Timestamp: time.Now().UnixMilli(),
		TraceId:   traceId,
	})
}

// localizeSeedData 把返回数据里正好是内置数据编码（内置角色、部门、岗位、定时任务、字典等，<领域>.seed.<名称>）的字符串
// 换成按请求语言的译文；其余数据原样返回。序列化失败时交回原数据，由 WriteJson 照常处理。
func localizeSeedData(ctx context.Context, data any) any {
	if data == nil {
		return nil
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return data
	}
	return json.RawMessage(i18n.LocalizeSeedJSON(i18n.FromContext(ctx), raw))
}

func resetBufferedErrorResponse(r *ghttp.Request) {
	r.Response.ClearBuffer()
	for _, name := range []string{
		"Content-Disposition",
		"Content-Encoding",
		"Content-Length",
		"Content-Type",
		"Transfer-Encoding",
	} {
		r.Response.Header().Del(name)
	}
}

func internalErrorLogCode(err error) int {
	if err == nil {
		return gcode.CodeNil.Code()
	}
	return gerror.Code(err).Code()
}

func internalErrorLogDetail(err error) string {
	return safelog.DiagnosticError(err)
}

// isFloodRejection 判断请求是不是因为访问太多被拒绝：限流，或者官网查库名额用完（portalread 自己合并记录）。
func isFloodRejection(err error, status int) bool {
	return status == http.StatusTooManyRequests || portalread.IsBusy(err)
}

func logRequestError(r *ghttp.Request, err error, status int) {
	if isFloodRejection(err, status) {
		// 在被刷接口时数量巨大且可预期，逐条带堆栈记录会让日志本身成为被放大的资源；请求监控仍按状态码统计。
		return
	}
	format := "HTTP 请求失败 path=%s traceId=%s errorCode=%d error=%s"
	args := []interface{}{r.URL.Path, responseTraceId(r), internalErrorLogCode(err), internalErrorLogDetail(err)}
	if status >= http.StatusInternalServerError {
		g.Log().Errorf(r.GetCtx(), format, args...)
		return
	}
	g.Log().Warningf(r.GetCtx(), format, args...)
}

// secureErrorResponse 决定返回给调用方的报错：客户端错误按请求语言返回提示和编码；内部错误只返回通用提示。
func secureErrorResponse(ctx context.Context, err error) (code int, reason, message string, status int) {
	if err == nil {
		return consts.CodeSuccess, "", "success", http.StatusOK
	}
	if reason, message, ok := inputerror.ClientText(ctx, err); ok {
		errorCode := gerror.Code(err).Code()
		return errorCode, reason, message, clientErrorHTTPStatus(errorCode)
	}
	return consts.CodeError, internalErrorKey, i18n.T(ctx, internalErrorKey, nil), http.StatusInternalServerError
}

func clientErrorHTTPStatus(code int) int {
	if code == consts.CodePermissionConflict {
		return http.StatusConflict
	}
	if code == consts.CodeBodyTooLarge {
		return http.StatusRequestEntityTooLarge
	}
	if code == consts.CodeTooManyRequests {
		return http.StatusTooManyRequests
	}
	if code == consts.CodeNotLoggedIn || code == consts.CodeTokenExpired || code == consts.CodeInvalidToken || code == gcode.CodeNotAuthorized.Code() {
		return http.StatusUnauthorized
	}
	if code == gcode.CodeSecurityReason.Code() || code == consts.CodeNoPermission || code == consts.CodeMfaSetupRequired || code == consts.CodeStepUpRequired || code == consts.CodeStepUpMfaRequired {
		return http.StatusForbidden
	}
	if code == gcode.CodeNotFound.Code() {
		return http.StatusNotFound
	}
	if code == gcode.CodeServerBusy.Code() {
		return http.StatusServiceUnavailable
	}
	if code == gcode.CodeValidationFailed.Code() || code == gcode.CodeInvalidParameter.Code() ||
		code == gcode.CodeMissingParameter.Code() || code == gcode.CodeInvalidOperation.Code() ||
		code == gcode.CodeNotFound.Code() || code == gcode.CodeInvalidRequest.Code() ||
		code == gcode.CodeBusinessValidationFailed.Code() {
		return http.StatusBadRequest
	}
	return httpStatusForErrorCode(code)
}

func shouldSkipResponseBody(status, bufferLength int, bytesWritten int64, contentType string) bool {
	if bufferLength > 0 || bytesWritten > 0 || status == http.StatusNotModified || status == http.StatusNoContent {
		return true
	}
	mediaType, _, _ := mime.ParseMediaType(contentType)
	return mediaType == "text/event-stream"
}

func httpStatusForErrorCode(code int) int {
	switch {
	case code >= 10001 && code <= 10002:
		return http.StatusUnauthorized
	case code == 10003:
		return http.StatusForbidden
	case code == 10004:
		return http.StatusUnauthorized
	case code >= 20001 && code <= 20099:
		return http.StatusBadRequest
	case code >= 30001 && code <= 30099:
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func responseForUnhandledHttpStatus(status int) (code int, message string, ok bool) {
	if status < http.StatusBadRequest {
		return 0, "", false
	}
	message = http.StatusText(status)
	if message == "" {
		message = "HTTP Error"
	}
	return consts.CodeError, message, true
}
