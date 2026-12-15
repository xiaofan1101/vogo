package backup

import (
	"encoding/json"

	"vogo/internal/consts"
)

// dropLogRestore 让恢复不改动日志和按日志对待的记录、流水（consts.LogTables）：日志谁都删不掉，恢复保留租户现有的，
// 备份里的不再写一遍；写回时这些表也不删现有的行（见 restoreTenantTablesTx）。备份文件里照样有这些数据，可随备份查阅。
func dropLogRestore(tables map[string]json.RawMessage) {
	for _, table := range consts.LogTables {
		delete(tables, table)
	}
}
