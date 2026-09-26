package middleware

import (
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
	"vogo/internal/fieldpolicy"
	"vogo/internal/security/safelog"
)

const internalErrorMessage = "系统内部错误，请稍后重试"

// JsonResponse 统一响应结构
type JsonResponse struct {
	Code      int         `json:"code"`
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
		code, msg, status := secureErrorResponse(err)
		logRequestError(r, err, status)
		// A flushed response cannot be replaced safely. Buffered content has not
		// reached the client yet, so discard it before writing the safe envelope.
		if r.Response.BytesWritten() > 0 {
			return
		}
		resetBufferedErrorResponse(r)
		r.Response.Status = status
		r.Response.WriteJson(JsonResponse{
			Code:      code,
			Message:   msg,
			Data:      nil,
			Timestamp: time.Now().UnixMilli(),
			TraceId:   responseTraceId(r),
		})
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
		Data:      data,
		Timestamp: time.Now().UnixMilli(),
		TraceId:   traceId,
	})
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

func logRequestError(r *ghttp.Request, err error, status int) {
	format := "HTTP 请求失败 path=%s traceId=%s errorCode=%d error=%s"
	args := []interface{}{r.URL.Path, responseTraceId(r), internalErrorLogCode(err), internalErrorLogDetail(err)}
	if status >= http.StatusInternalServerError {
		g.Log().Errorf(r.GetCtx(), format, args...)
		return
	}
	g.Log().Warningf(r.GetCtx(), format, args...)
}

func secureErrorResponse(err error) (code int, message string, status int) {
	if err == nil {
		return consts.CodeSuccess, "success", http.StatusOK
	}
	errorCode := gerror.Code(err).Code()
	if isSafeClientErrorCode(errorCode) {
		return errorCode, safeClientMessage(clientErrorMessage(err)), clientErrorHTTPStatus(errorCode)
	}
	return consts.CodeError, internalErrorMessage, http.StatusInternalServerError
}

func clientErrorMessage(err error) string {
	if current := gerror.Current(err); current != nil {
		return current.Error()
	}
	return ""
}

func safeClientMessage(message string) string {
	message = strings.TrimSpace(message)
	if message == "" || len(message) > 512 || strings.ContainsAny(message, "\r\n\x00") {
		return "请求处理失败"
	}
	return message
}

func isSafeClientErrorCode(code int) bool {
	return (code >= 10001 && code <= 10004) ||
		(code >= 20001 && code <= 30099) ||
		code == gcode.CodeValidationFailed.Code() || code == gcode.CodeInvalidParameter.Code() ||
		code == gcode.CodeMissingParameter.Code() || code == gcode.CodeInvalidOperation.Code() ||
		code == gcode.CodeNotAuthorized.Code() || code == gcode.CodeSecurityReason.Code() ||
		code == gcode.CodeNotFound.Code() || code == gcode.CodeInvalidRequest.Code() ||
		code == gcode.CodeBusinessValidationFailed.Code() || code == gcode.CodeServerBusy.Code()
}

func clientErrorHTTPStatus(code int) int {
	if code == consts.CodePermissionConflict {
		return http.StatusConflict
	}
	if code == consts.CodeNotLoggedIn || code == consts.CodeTokenExpired || code == consts.CodeInvalidToken || code == gcode.CodeNotAuthorized.Code() {
		return http.StatusUnauthorized
	}
	if code == gcode.CodeSecurityReason.Code() || code == consts.CodeNoPermission {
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
