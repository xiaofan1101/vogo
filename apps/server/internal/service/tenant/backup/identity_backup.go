package backup

import (
	"encoding/json"
	"fmt"

	"vogo/internal/security/directory"
	systemservice "vogo/internal/service/system"
	"vogo/internal/snapshot"
)

// identityRestoreSyncRunMessage 是恢复后同步记录的错误说明（编码，同步记录列表按查看人的语言渲染）。
const identityRestoreSyncRunMessage = "backup.restore_identity_sync_preview_again"

// Even a same-tenant restore must not re-enable old login assertions or queued sync work.
func prepareIdentityRestore(tables map[string]json.RawMessage) error {
	for _, table := range []string{"admin_identity_source", "admin_external_identity", "admin_identity_ticket", "admin_identity_sync_run"} {
		raw, ok := tables[table]
		if !ok {
			continue
		}
		rows, err := snapshot.DecodeRestoreRows(raw)
		if err != nil {
			return err
		}
		for _, row := range rows {
			switch table {
			case "admin_identity_source":
				row["status"] = 2
				row["version"] = snapshot.RestoreInt64(row["version"]) + 1
			case "admin_external_identity":
				row["source_version"] = 0
				row["valid_until"] = "1970-01-01T00:00:00Z"
			case "admin_identity_ticket":
				row["expires_at"] = "1970-01-01T00:00:00Z"
			case "admin_identity_sync_run":
				row["status"] = "failed"
				row["snapshot"] = map[string]any{}
				row["error_message"] = identityRestoreSyncRunMessage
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

// Configuration is decrypted before references are rewritten and re-encrypted for
// the restored tenant afterwards. Never retain old-tenant department identifiers.
func (r *tenantRestoreRewriter) rewriteIdentityOrganization(table string, row map[string]interface{}) error {
	if table != "admin_identity_source" {
		return nil
	}
	settings := snapshot.RestoreJSONObject(row["settings"])
	raw, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	var cfg directory.Config
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	cfg.Kind, _ = row["kind"].(string)
	if err = cfg.ValidateOrganization(); err != nil {
		return err
	}
	if cfg.LoginOnly() {
		return nil
	}
	org := snapshot.RestoreJSONObject(settings["organization"])
	rewrite := func(m map[string]interface{}, key string) error {
		value := m[key]
		if snapshot.IsZeroRestoreRef(value) {
			return nil
		}
		next, ok := r.lookupReference("admin_dept", value)
		if !ok {
			return fmt.Errorf("organization mapping references missing department")
		}
		m[key] = systemservice.StrconvIdentity(snapshot.RestoreInt64(next))
		return nil
	}
	if err := rewrite(org, "rootDeptId"); err != nil {
		return err
	}
	if mappings, ok := org["mappings"].([]interface{}); ok {
		for _, raw := range mappings {
			if err := rewrite(snapshot.RestoreJSONObject(raw), "deptId"); err != nil {
				return err
			}
		}
	}
	settings["organization"] = org
	row["settings"] = settings
	return nil
}
