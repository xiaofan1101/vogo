package backup

import (
	"encoding/json"
)

// Restore preserves audit history but never resumes outbound work or enables a
// restored channel. Credentials are re-encrypted by the tenant restore rewriter.
func prepareNotificationRestore(tables map[string]json.RawMessage) error {
	for _, name := range []string{"notification_channel", "notification_delivery"} {
		raw, ok := tables[name]
		if !ok {
			continue
		}
		rows, err := decodeRestoreRows(raw)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if name == "notification_channel" {
				row["status"] = 2
			} else if status := stringFromJSON(row["status"]); status != "sent" {
				row["status"] = "cancelled"
				// 存编码，投递记录列表按查看人的语言渲染（status=cancelled 区分系统写的说明与渠道返回的原文）。
				row["error"] = "backup.restore_notification_cancelled"
				row["lease_until"] = nil
			}
		}
		encoded, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		tables[name] = encoded
	}
	return nil
}
