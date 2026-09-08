package service

import "encoding/json"

// Even a same-tenant restore must not re-enable old login assertions or queued sync work.
func prepareIdentityRestore(tables map[string]json.RawMessage) error {
	for _, table := range []string{"admin_identity_source", "admin_external_identity", "admin_identity_ticket", "admin_identity_sync_run"} {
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
			case "admin_identity_ticket":
				row["expires_at"] = "1970-01-01T00:00:00Z"
			case "admin_identity_sync_run":
				row["status"] = "failed"
				row["snapshot"] = map[string]any{}
				row["error_message"] = "备份恢复后请重新预览"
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
