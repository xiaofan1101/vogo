package backup

import (
	"encoding/json"

	"vogo/internal/consts"
)

// dropLogRestore 让恢复不改动日志（consts.LogTables）：日志谁都删不掉，同租户恢复保留租户现有的日志，备份里的日志不再写一遍；
// 恢复成新租户时不带过去（那是原租户的记录）。备份文件里照样有这些日志，可随备份查阅。
func dropLogRestore(tables map[string]json.RawMessage) {
	for _, table := range consts.LogTables {
		delete(tables, table)
	}
}
