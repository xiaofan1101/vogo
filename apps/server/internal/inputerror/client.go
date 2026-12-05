package inputerror

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/i18n"
)

const clientMessageMaxBytes = 512

// RequestFailedKey 是报错信息不能原样返回（空白、过长、多行）时给调用方的通用提示。
const RequestFailedKey = "common.request_failed"

// ClientText 返回可以告诉调用方的报错：编码（reason）和按请求语言渲染的提示。按编码创建的报错和校验标签里写的编码都翻译；
// 还没改成编码的报错原样返回提示、编码为空。数据库等内部错误返回 false，调用方应改用通用提示并在服务端记录原始错误。
func ClientText(ctx context.Context, err error) (reason, message string, ok bool) {
	if err == nil || !IsClientErrorCode(gerror.Code(err).Code()) {
		return "", "", false
	}
	if keyed, found := Message(err); found {
		return keyed.Key, i18n.Render(ctx, keyed), true
	}
	current := ""
	if top := gerror.Current(err); top != nil {
		current = strings.TrimSpace(top.Error())
	}
	if i18n.Has(current) {
		return current, i18n.T(ctx, current, nil), true
	}
	if safe := SafeMessage(current); safe != "" {
		return "", safe, true
	}
	return RequestFailedKey, i18n.T(ctx, RequestFailedKey, nil), true
}

// ClientMessage 返回可以展示给调用方的默认语言（中文）提示，用于写进表里或日志；直接返回给调用方的报错用 ClientText 按请求语言渲染。
// 数据库等内部错误返回 false。
func ClientMessage(err error) (string, bool) {
	_, message, ok := ClientText(context.Background(), err)
	return message, ok
}

// SafeMessage 拒绝空白、过长或多行的信息，避免把诊断内容原样返回给调用方；不能返回时为空。
func SafeMessage(message string) string {
	message = strings.TrimSpace(message)
	if message == "" || len(message) > clientMessageMaxBytes || strings.ContainsAny(message, "\r\n\x00") {
		return ""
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
