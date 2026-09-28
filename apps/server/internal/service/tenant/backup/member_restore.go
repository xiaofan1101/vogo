package backup

import (
	"encoding/json"

	systemservice "vogo/internal/service/system"
	"vogo/internal/snapshot"
	"vogo/utility"
)

var memberAuthSecurityTables = map[string]bool{
	"tenant_member_oauth_provider": true, "tenant_member_identity": true, "tenant_member_oauth_flow": true,
	"tenant_member_identity_event": true, "tenant_member_oauth_revoke_task": true, "tenant_member_qr_session": true,
	"tenant_member_phone_identity": true, "tenant_member_sms_config": true, "tenant_member_sms_challenge": true,
	"tenant_member_sms_budget": true, "tenant_member_operation_grant": true,
}

// Business backup restore never rolls credential state backward or copies it to another tenant.
// Existing credentials stay current; a fresh tenant must provision and verify its own credentials.
func prepareMemberAuthRestore(tables map[string]json.RawMessage) error {
	for table := range memberAuthSecurityTables {
		delete(tables, table)
	}
	if raw, ok := tables["auth_session_version"]; ok {
		rows, err := snapshot.DecodeRestoreRows(raw)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if snapshot.StringFromJSON(row["principal_type"]) == systemservice.SessionPrincipalMember {
				row["version"] = utility.GenID()
			}
		}
		encoded, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		tables["auth_session_version"] = encoded
	}
	return nil
}
