package i18n

import "strings"

// IsInboxTextKey 判断编码是否为系统站内信（后台站内信、会员消息）的标题或正文：登记在 inbox.json，或在各模块自己的翻译表里
// 以 inbox_ 开头命名（如 flow.inbox_todo_title）。收件箱按译文搜索时只在这些编码里找。
func IsInboxTextKey(key string) bool {
	return strings.HasPrefix(key, "inbox.") || strings.Contains(key, ".inbox_")
}

// InboxTextKeys 返回全部系统站内信编码。
func InboxTextKeys() []string {
	return Keys(IsInboxTextKey)
}
