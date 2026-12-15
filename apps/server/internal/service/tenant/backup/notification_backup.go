package backup

import (
	"encoding/json"
)

// prepareNotificationRestore 让恢复出的通知渠道一律停用，不恢复对外投递。通知投递记录按日志对待（consts.LogTables），
// 恢复不改动，不在这里。
func prepareNotificationRestore(tables map[string]json.RawMessage) error {
	raw, ok := tables["notification_channel"]
	if !ok {
		return nil
	}
	rows, err := decodeRestoreRows(raw)
	if err != nil {
		return err
	}
	for _, row := range rows {
		row["status"] = 2
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	tables["notification_channel"] = encoded
	return nil
}
