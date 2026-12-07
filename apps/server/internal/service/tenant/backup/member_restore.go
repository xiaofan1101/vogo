package backup

import (
	"encoding/json"

	systemservice "vogo/internal/service/system"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/snapshot"
	"vogo/utility"
)

var memberAuthSecurityTables = map[string]bool{
	"tenant_member_oauth_provider": true, "tenant_member_identity": true, "tenant_member_oauth_flow": true,
	"tenant_member_identity_event": true, "tenant_member_oauth_revoke_task": true, "tenant_member_qr_session": true,
	"tenant_member_phone_identity": true, "tenant_member_sms_challenge": true,
	"tenant_member_operation_grant": true,
}

// Business backup restore never rolls credential state backward or copies it to another tenant.
// Existing credentials stay current; a fresh tenant must provision and verify its own credentials.
func prepareMemberAuthRestore(tables map[string]json.RawMessage) error {
	for table := range memberAuthSecurityTables {
		delete(tables, table)
	}
	// 会员短信登录配置存在系统配置里：备份里的旧值不恢复，目标租户现有的这一行在恢复时保留（见 tenantRestoreKeptRows）。
	if raw, ok := tables["sys_config"]; ok {
		rows, err := snapshot.DecodeRestoreRows(raw)
		if err != nil {
			return err
		}
		kept := rows[:0:0]
		for _, row := range rows {
			if snapshot.StringFromJSON(row["key"]) != systemconfig.MemberSMSLoginKey {
				kept = append(kept, row)
			}
		}
		encoded, err := json.Marshal(kept)
		if err != nil {
			return err
		}
		tables["sys_config"] = encoded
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

// attachmentChunkUploadTables 是进行中的大文件分片上传（续传记录和已收到的分片），指向存储里还没合并的分片。
// 恢复时不回滚也不复制到新租户：同租户恢复保留目标租户当前的记录，恢复成新租户时不带过去。
var attachmentChunkUploadTables = []string{"sys_attachment_chunk_upload", "sys_attachment_chunk_part"}

func dropAttachmentChunkUploadRestore(tables map[string]json.RawMessage) {
	for _, table := range attachmentChunkUploadTables {
		delete(tables, table)
	}
}
