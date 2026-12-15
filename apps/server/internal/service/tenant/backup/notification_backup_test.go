package backup

import (
	"encoding/json"
	"testing"
)

// 恢复出的通知渠道一律停用，不恢复对外投递。
func TestNotificationRestoreDisablesChannels(t *testing.T) {
	tables := map[string]json.RawMessage{"notification_channel": json.RawMessage(`[{"id":1,"tenant_id":"old","status":1}]`)}
	if err := prepareNotificationRestore(tables); err != nil {
		t.Fatal(err)
	}
	rows, err := decodeRestoreRows(tables["notification_channel"])
	if err != nil {
		t.Fatal(err)
	}
	if restoreInt64(rows[0]["status"]) != 2 {
		t.Fatal("restored channel enabled")
	}
}
