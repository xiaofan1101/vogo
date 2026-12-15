package backup

import (
	"encoding/json"
)

// prepareIdentityRestore 让恢复不重新启用旧的登录断言：身份源停用并换新版本，从备份写回的外部身份立即失效（两边都有的管理员的
// 外部身份保持现状，见 restoreKeptRowsFor）。身份源同步记录按日志对待（consts.LogTables）、一次性的登录票据保持现状
// （adminSecurityRestoreTables），都不在这里。
func prepareIdentityRestore(tables map[string]json.RawMessage) error {
	for _, table := range []string{"admin_identity_source", "admin_external_identity"} {
		raw, ok := tables[table]
		if !ok {
			continue
		}
		rows, err := decodeRestoreRows(raw)
		if err != nil {
			return err
		}
		for _, row := range rows {
			switch table {
			case "admin_identity_source":
				row["status"] = 2
				row["version"] = restoreInt64(row["version"]) + 1
			case "admin_external_identity":
				row["source_version"] = 0
				row["valid_until"] = "1970-01-01T00:00:00Z"
			}
		}
		encoded, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		tables[table] = encoded
	}
	return nil
}
