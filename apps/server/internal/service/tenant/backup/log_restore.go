package backup

import "encoding/json"

// auditLogTables 是操作日志、后台登录日志和会员登录日志。日志谁都删不掉，恢复也不改动它们：同租户恢复保留租户现有的日志，
// 备份里的日志不再写一遍；恢复成新租户时不带过去（那是原租户的操作记录）。备份文件里照样有这些日志，可随备份查阅。
var auditLogTables = []string{"sys_log", "sys_login_log", "tenant_member_login_log"}

func dropAuditLogRestore(tables map[string]json.RawMessage) {
	for _, table := range auditLogTables {
		delete(tables, table)
	}
}
