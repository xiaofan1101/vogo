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
	"vogo/internal/security/safelog"
)

const taskCenterInternalErrorMessage = "系统内部错误，请稍后重试"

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
	r.Middleware.Next()

	// 已经有自定义响应内容，或明确要求无正文时，不再包装。
	if shouldSkipResponseBody(
		r.Response.Status,
		r.Response.BufferLength(),
		r.Response.BytesWritten(),
		r.Response.Header().Get("Content-Type"),
	) {
		if err := r.GetError(); err != nil {
			if _, _, status, matched := taskCenterErrorResponse(r.URL.Path, err); matched {
				logTaskCenterRequestError(r, err, status)
			}
		}
		return
	}

	var (
		code = 0
		msg  = "success"
		data = r.GetHandlerResponse()
		err  = r.GetError()
	)

	if err != nil {
		if taskCode, taskMessage, taskStatus, matched := taskCenterErrorResponse(r.URL.Path, err); matched {
			code, msg = taskCode, taskMessage
			r.Response.Status = taskStatus
			logTaskCenterRequestError(r, err, taskStatus)
		} else {
			code = gerror.Code(err).Code()
			if code == gcode.CodeNil.Code() {
				code = -1
			}
			msg = err.Error()
			r.Response.Status = httpStatusForErrorCode(code)
		}
		data = nil
	} else if statusCode, statusMsg, ok := responseForUnhandledHttpStatus(r.Response.Status); ok {
		code = statusCode
		msg = statusMsg
		data = nil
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

func taskCenterInternalLogCode(err error) int {
	if err == nil {
		return gcode.CodeNil.Code()
	}
	return gerror.Code(err).Code()
}

func taskCenterLogDetail(err error) string {
	return safelog.DiagnosticError(err)
}

func logTaskCenterRequestError(r *ghttp.Request, err error, status int) {
	format := "任务与 Agent 管理请求失败 path=%s traceId=%s errorCode=%d error=%s"
	args := []interface{}{r.URL.Path, responseTraceId(r), taskCenterInternalLogCode(err), taskCenterLogDetail(err)}
	if status >= http.StatusInternalServerError {
		g.Log().Errorf(r.GetCtx(), format, args...)
		return
	}
	g.Log().Warningf(r.GetCtx(), format, args...)
}

func responseTraceId(r *ghttp.Request) string {
	traceId := r.GetCtxVar(consts.CtxKeyTraceId).String()
	if traceId == "" {
		traceId = r.GetHeader("X-Request-Id")
	}
	return traceId
}

func taskCenterErrorResponse(path string, err error) (code int, message string, status int, matched bool) {
	if err == nil || !isTaskCenterAPIPath(path) {
		return 0, "", 0, false
	}
	errorCode := gerror.Code(err).Code()
	if isSafeClientErrorCode(errorCode) {
		return errorCode, safeTaskCenterClientMessage(taskCenterClientErrorMessage(err)), taskCenterHTTPStatus(errorCode), true
	}
	return consts.CodeError, taskCenterInternalErrorMessage, http.StatusInternalServerError, true
}

func taskCenterClientErrorMessage(err error) string {
	if current := gerror.Current(err); current != nil {
		return current.Error()
	}
	return ""
}

func safeTaskCenterClientMessage(message string) string {
	message = strings.TrimSpace(message)
	if message == "" || len(message) > 512 || strings.ContainsAny(message, "\r\n\x00") {
		return "请求处理失败"
	}
	return message
}

func isTaskCenterAPIPath(path string) bool {
	return strings.HasPrefix(path, "/api/v1/admin/job-center/") || path == "/api/v1/admin/job-center" ||
		strings.HasPrefix(path, "/api/v1/admin/agent-manager/") || path == "/api/v1/admin/agent-manager" ||
		strings.HasPrefix(path, "/api/v1/job/v1/") || path == "/api/v1/job/v1"
}

func isSafeClientErrorCode(code int) bool {
	return (code >= 10001 && code <= 10004) ||
		(code >= 20001 && code <= 30099) ||
		code == gcode.CodeValidationFailed.Code() || code == gcode.CodeInvalidParameter.Code() ||
		code == gcode.CodeMissingParameter.Code() || code == gcode.CodeInvalidOperation.Code() ||
		code == gcode.CodeNotAuthorized.Code() || code == gcode.CodeSecurityReason.Code() ||
		code == gcode.CodeNotFound.Code() || code == gcode.CodeInvalidRequest.Code() ||
		code == gcode.CodeBusinessValidationFailed.Code()
}

func taskCenterHTTPStatus(code int) int {
	if code == gcode.CodeNotAuthorized.Code() || code == gcode.CodeSecurityReason.Code() || code == consts.CodeNoPermission {
		return http.StatusForbidden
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
