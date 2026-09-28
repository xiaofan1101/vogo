package backup

import (
	"encoding/json"

	"vogo/internal/snapshot"
)

// Restore preserves audit history but never resumes outbound work or enables a
// restored channel. Credentials are re-encrypted by the tenant restore rewriter.
func prepareNotificationRestore(tables map[string]json.RawMessage) error {
	for _, name := range []string{"notification_channel", "notification_delivery"} {
		raw, ok := tables[name]
		if !ok {
			continue
		}
		rows, err := snapshot.DecodeRestoreRows(raw)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if name == "notification_channel" {
				row["status"] = 2
			} else if status := snapshot.StringFromJSON(row["status"]); status != "sent" {
				row["status"] = "cancelled"
				row["error"] = "备份恢复取消外部通知投递"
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
