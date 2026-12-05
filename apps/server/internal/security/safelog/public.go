package safelog

import (
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"

	"vogo/internal/i18n"
	"vogo/internal/inputerror"
)

// 写进表里的失败原因用的编码（common.json）：数据库错误的通用提示、多个错误的汇总、不翻译的原文。
const (
	DatabaseErrorKey = "common.database_error"
	JoinedErrorsKey  = "common.errors_joined"
	RawTextKey       = "common.text"
)

// DatabaseErrorMessage 替换展示给前端的数据库错误。数据库错误带 SQL 语句和参数，完整内容只写服务端日志。
var DatabaseErrorMessage = i18n.Text(i18n.Default, DatabaseErrorKey, nil)

// PublicMessage 把错误转成可以写进表、读出时按查看人语言渲染的文字（编码和参数），原文最多 limit 个字符：
//   - errors.Join 汇总的多个错误逐个转换，放进 JoinedErrorsKey 的列表参数；
//   - 按编码创建的报错（inputerror，含 Internal、Wrap）用它的编码，参数里的底层报错按本规则转换；
//   - 错误链里有数据库错误时用 DatabaseErrorKey；
//   - 其余（第三方返回的原文等）按 PublicText 处理后放进 RawTextKey 的参数，不翻译。
//
// 写入时把 Key 存进文字列、Params 经 i18n.ParamsJSON 存进参数列；完整诊断仍应另用 DiagnosticError 写日志。
func PublicMessage(err error, limit int) i18n.Message {
	if err == nil {
		return i18n.Message{}
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		items := i18n.List{}
		for _, item := range joined.Unwrap() {
			if item != nil {
				items = append(items, PublicMessage(item, limit))
			}
		}
		return i18n.M(JoinedErrorsKey, i18n.Params{"errors": items})
	}
	if message, ok := inputerror.Message(err); ok {
		return i18n.Message{Key: message.Key, Params: publicParams(message.Params, limit)}
	}
	if containsDatabaseError(err) {
		return i18n.M(DatabaseErrorKey)
	}
	return i18n.M(RawTextKey, i18n.Params{"text": PublicText(err.Error(), limit)})
}

func publicParams(params i18n.Params, limit int) i18n.Params {
	if len(params) == 0 {
		return params
	}
	converted := make(i18n.Params, len(params))
	for name, value := range params {
		converted[name] = publicParamValue(value, limit)
	}
	return converted
}

func publicParamValue(value any, limit int) any {
	switch typed := value.(type) {
	case error:
		return PublicMessage(typed, limit)
	case i18n.Message:
		return i18n.Message{Key: typed.Key, Params: publicParams(typed.Params, limit)}
	case i18n.List:
		items := make(i18n.List, len(typed))
		for index, item := range typed {
			items[index] = publicParamValue(item, limit)
		}
		return items
	default:
		return value
	}
}

var (
	publicURLPattern        = regexp.MustCompile(`https?://[^\s]+`)
	publicWhitespacePattern = regexp.MustCompile(`\s+`)
)

// PublicError 把错误转成可以存库并展示给前端的单行文本，最多 limit 个字符。
// 与 DiagnosticError 不同：只取错误消息，不带堆栈；错误链中含数据库错误时整段换成 DatabaseErrorMessage；
// errors.Join 汇总的多个错误逐个处理后用“；”连接；其余按 PublicText 处理。完整诊断仍应另用 DiagnosticError 写日志。
func PublicError(err error, limit int) string {
	if err == nil {
		return ""
	}
	return PublicText(publicErrorMessage(err), limit)
}

// PublicText 把已有的错误文本处理成可以展示给前端的单行文本：去掉凭据、URL 的口令、查询串和片段，
// 合并空白和换行，按字符截断到 limit 个字符。
func PublicText(text string, limit int) string {
	text = publicURLPattern.ReplaceAllStringFunc(text, func(raw string) string {
		parsed, err := url.Parse(strings.TrimRight(raw, ".,;"))
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return "[REDACTED URL]"
		}
		parsed.RawQuery, parsed.Fragment, parsed.User = "", "", nil
		return parsed.String()
	})
	text = redactCredentials(text)
	text = strings.TrimSpace(publicWhitespacePattern.ReplaceAllString(text, " "))
	if limit > 0 {
		if runes := []rune(text); len(runes) > limit {
			text = string(runes[:limit])
		}
	}
	return text
}

func publicErrorMessage(err error) string {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		parts := make([]string, 0)
		for _, item := range joined.Unwrap() {
			if item == nil {
				continue
			}
			if message := publicErrorMessage(item); message != "" {
				parts = append(parts, message)
			}
		}
		return strings.Join(parts, "；")
	}
	if containsDatabaseError(err) {
		return DatabaseErrorMessage
	}
	return err.Error()
}

// containsDatabaseError 判断错误链中是否有 GoFrame 数据库错误（gcode.CodeDbOperationError）。
func containsDatabaseError(err error) bool {
	for err != nil {
		if coded, ok := err.(interface{ Code() gcode.Code }); ok && coded.Code() == gcode.CodeDbOperationError {
			return true
		}
		if joined, ok := err.(interface{ Unwrap() []error }); ok {
			for _, item := range joined.Unwrap() {
				if containsDatabaseError(item) {
					return true
				}
			}
			return false
		}
		err = errors.Unwrap(err)
	}
	return false
}
