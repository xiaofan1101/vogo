package identity

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"vogo/internal/security/directory"
)

// identityLoginNameMaxRunes 企业目录登录名规范化后的最大长度，与登录日志 username 列（varchar(64)）一致：
// 记不进日志的失败不会计入失败锁定。
const identityLoginNameMaxRunes = 64

// normalizeIdentityLoginName 企业目录登录名用于限流、失败计数和查询目录的形式：去掉首尾空白，NFKC 规范化后转小写，
// 全角半角、兼容字符、组合附加符和大小写不同的写法得到同一个名字，换写法不能各有一份计数。
// 含控制字符、格式字符（零宽字符、双向控制符等）或不是合法 UTF-8 的名字直接拒绝：目录可能忽略这些字符匹配到同一账号，
// 计数却按另一个字符串算。规范化后为空或超过长度上限同样拒绝。
func normalizeIdentityLoginName(raw string) (string, bool) {
	if !utf8.ValidString(raw) {
		return "", false
	}
	name := strings.TrimSpace(raw)
	if hasInvisibleRune(name) {
		return "", false
	}
	// 转小写可能产生新的可组合序列，再规范化一次保证结果稳定。
	name = strings.TrimSpace(norm.NFKC.String(strings.ToLower(norm.NFKC.String(name))))
	if name == "" || hasInvisibleRune(name) || utf8.RuneCountInString(name) > identityLoginNameMaxRunes {
		return "", false
	}
	return name, true
}

func hasInvisibleRune(value string) bool {
	return strings.IndexFunc(value, func(r rune) bool { return unicode.In(r, unicode.Cc, unicode.Cf) }) >= 0
}

// identityFailureRecordName 凭据错误记在哪个名字上：目录找到了账号条目时记在条目的登录名上，与条目闸门检查的名字一致，
// 输入的写法再怎么变也落到同一个计数；没有找到条目或条目登录名无法规范化时记在规范化后的输入上。
func identityFailureRecordName(typed string, entry directory.User) string {
	if entry.ID == "" {
		return typed
	}
	if name, ok := normalizeIdentityLoginName(entry.Username); ok {
		return name
	}
	return typed
}
