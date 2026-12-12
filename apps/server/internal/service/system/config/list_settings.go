package config

import (
	"regexp"
	"strings"
)

// extensionPattern 是一个文件后缀：点加 1 到 16 个小写字母或数字。上传时按文件名最后一个点之后的部分比较，
// 所以 .tar.gz 这类多段后缀不会生效，不允许保存。
var extensionPattern = regexp.MustCompile(`^\.[a-z0-9]{1,16}$`)

// normalizeExtension 把一个后缀规范成小写、以点开头的写法，如 PDF → .pdf。
func normalizeExtension(part string) string {
	ext := strings.ToLower(strings.TrimSpace(part))
	if ext != "" && !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return ext
}

// OperationLogModules 是操作日志里可以选择「连查看操作也记录」的模块：后台接口 /admin/ 后的第一段路由，
// 顺序与后台菜单大致一致，页面按这个顺序列出。始终记录的模块见 AlwaysAuditedOperationLogModules，不在列表里。
// 新增路由分组时要加进来，并在翻译表补上 operlog.modules.<模块> 名称（middleware 的测试会检查）。
var OperationLogModules = []string{
	"auth", "dashboard", "user", "role", "menu", "dept", "post",
	"dict-type", "dict-data", "config", "attachment", "gallery", "storage-config", "encryption", "lock-screen",
	"export-task", "data-export", "queue", "cron", "identity-source", "subscription",
	"monitor", "online", "login-log", "oper-log",
	"platform", "config-center", "job-center", "member", "agent-manager", "server-center", "cms",
	"open-api", "notice", "sms", "flow-center", "log-forward", "profiling",
}

// AlwaysAuditedOperationLogModules 是所有操作（含查看）都记操作日志、不受模块配置影响的模块：
// 已删除数据的恢复会改变实际权限、彻底删除不可撤销，通知中心改的是通知渠道凭据。
var AlwaysAuditedOperationLogModules = []string{"notification-center", "deleted-data"}
