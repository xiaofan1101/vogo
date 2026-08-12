package middleware

import (
	"net/http"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/consts"
)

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
	if shouldSkipResponseBody(r.Response.Status, r.Response.BufferLength()) {
		return
	}

	var (
		code = 0
		msg  = "success"
		data = r.GetHandlerResponse()
		err  = r.GetError()
	)

	if err != nil {
		code = gerror.Code(err).Code()
		if code == gcode.CodeNil.Code() {
			code = -1
		}
		msg = err.Error()
		data = nil

		r.Response.Status = httpStatusForErrorCode(code)
	} else if statusCode, statusMsg, ok := responseForUnhandledHttpStatus(r.Response.Status); ok {
		code = statusCode
		msg = statusMsg
		data = nil
	}

	// 获取 traceId
	traceId := r.GetCtxVar(consts.CtxKeyTraceId).String()
	if traceId == "" {
		traceId = r.GetHeader("X-Request-Id")
	}

	r.Response.WriteJson(JsonResponse{
		Code:      code,
		Message:   msg,
		Data:      data,
		Timestamp: time.Now().UnixMilli(),
		TraceId:   traceId,
	})
}

func shouldSkipResponseBody(status, bufferLength int) bool {
	return bufferLength > 0 || status == http.StatusNotModified || status == http.StatusNoContent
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
