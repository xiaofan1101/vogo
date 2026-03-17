package middleware

import (
	"net/http"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
)

// JsonResponse 统一响应结构
type JsonResponse struct {
	Code    int         `json:"code"`
	Data    interface{} `json:"data"`
	Message string      `json:"message"`
	Error   interface{} `json:"error"`
}

// ResponseHandler 统一响应包装中间件
func ResponseHandler(r *ghttp.Request) {
	r.Middleware.Next()

	// 已经有自定义的响应内容，不再包装
	if r.Response.BufferLength() > 0 {
		return
	}

	var (
		code    = 0
		msg     = "ok"
		errData interface{}
		data    = r.GetHandlerResponse()
		err     = r.GetError()
	)

	if err != nil {
		code = gerror.Code(err).Code()
		if code == gcode.CodeNil.Code() {
			code = -1
		}
		msg = err.Error()
		errData = gerror.Current(err).Error()
		data = nil

		httpStatus := http.StatusInternalServerError
		switch {
		case code >= 10001 && code <= 10002:
			httpStatus = http.StatusUnauthorized
		case code == 10003:
			httpStatus = http.StatusForbidden
		case code == 10004:
			httpStatus = http.StatusUnauthorized
		case code >= 20001 && code <= 20099:
			httpStatus = http.StatusBadRequest
		}
		r.Response.Status = httpStatus
	}

	r.Response.WriteJson(JsonResponse{
		Code:    code,
		Data:    data,
		Message: msg,
		Error:   errData,
	})
}
