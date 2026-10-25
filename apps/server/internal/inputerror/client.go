package inputerror

import (
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
)

const (
	clientMessageMaxBytes = 512
	fallbackClientMessage = "请求处理失败"
)

// ClientMessage 返回可以展示给调用方的错误信息：只有参数、业务校验等客户端错误码返回最外层信息；
// 数据库等内部错误返回 false，调用方应改用通用提示并在服务端记录原始错误。
func ClientMessage(err error) (string, bool) {
	if err == nil || !IsClientErrorCode(gerror.Code(err).Code()) {
		return "", false
	}
	message := ""
	if current := gerror.Current(err); current != nil {
		message = current.Error()
	}
	return SafeMessage(message), true
}

// SafeMessage 拒绝空白、过长或多行的信息，避免把诊断内容原样返回给调用方。
func SafeMessage(message string) string {
	message = strings.TrimSpace(message)
	if message == "" || len(message) > clientMessageMaxBytes || strings.ContainsAny(message, "\r\n\x00") {
		return fallbackClientMessage
	}
	return message
}

// IsClientErrorCode 判断错误码是否属于可以直接告诉调用方的客户端错误。
func IsClientErrorCode(code int) bool {
	return (code >= 10001 && code <= 10004) ||
		(code >= 20001 && code <= 30099) ||
		code == gcode.CodeValidationFailed.Code() || code == gcode.CodeInvalidParameter.Code() ||
		code == gcode.CodeMissingParameter.Code() || code == gcode.CodeInvalidOperation.Code() ||
		code == gcode.CodeNotAuthorized.Code() || code == gcode.CodeSecurityReason.Code() ||
		code == gcode.CodeNotFound.Code() || code == gcode.CodeInvalidRequest.Code() ||
		code == gcode.CodeBusinessValidationFailed.Code() || code == gcode.CodeServerBusy.Code()
}
