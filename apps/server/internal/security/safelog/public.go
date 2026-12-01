package safelog

import (
	"errors"
	"net/url"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/errors/gcode"
)

// DatabaseErrorMessage 替换展示给前端的数据库错误。数据库错误带 SQL 语句和参数，完整内容只写服务端日志。
const DatabaseErrorMessage = "数据库操作失败，详见服务端日志"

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
