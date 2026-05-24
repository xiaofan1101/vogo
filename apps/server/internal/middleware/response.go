package middleware

import (
	"net/http"
	"strings"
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
	if isWebSocketUpgrade(r) {
		r.Middleware.Next()
		return
	}

	r.Middleware.Next()

	// 已经有自定义的响应内容，不再包装
	if r.Response.BufferLength() > 0 {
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

func isWebSocketUpgrade(r *ghttp.Request) bool {
	if r == nil || r.Request == nil {
		return false
	}
	return strings.EqualFold(r.GetHeader("Upgrade"), "websocket")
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
