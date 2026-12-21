package backup

import (
	"bytes"
	"encoding/json"
	"regexp"

	"github.com/gogf/gf/v2/errors/gerror"
)

// tenantDataExportSecretColumnPattern 匹配名字像口令、密钥、令牌、哈希、密文、凭据的列。导出范围内命中的每一列
// 都必须在下面的剔除清单或放行清单里（守卫测试 TestDataExportClassifiesEverySecretLookingColumnPostgres）。
var tenantDataExportSecretColumnPattern = regexp.MustCompile(`password|passwd|secret|cipher|token|hash|key|recovery|credential|settings|private|salt|mfa|otp|challenge|proof|nonce|signature|(^|_)mac($|_)`)

// tenantDataExportStrippedColumns 是导出时整列删除的列（表 → 列 → 原因的编码），原因按导出语言写进导出包的说明文件。
// 剔除的是登录凭据、密钥、密文和只用于防重放、防伪造的哈希：租户拿到也无法使用，泄露却会扩大风险。
var tenantDataExportStrippedColumns = map[string]map[string]string{
	"public.tenant_payment": {"raw_payload": "backup.export_stripped_payment_callback_raw"},
	"shared.admin_user": {
		"password":           "backup.export_stripped_password_hash",
		"password_history":   "backup.export_stripped_password_history",
		"mfa_secret":         "backup.export_stripped_mfa_secret",
		"mfa_recovery_codes": "backup.export_stripped_mfa_recovery_codes",
	},
	"shared.tenant_member": {
		"password":           "backup.export_stripped_member_password_hash",
		"password_history":   "backup.export_stripped_member_password_history",
		"mfa_secret":         "backup.export_stripped_member_mfa_secret",
		"mfa_recovery_codes": "backup.export_stripped_member_mfa_recovery_codes",
	},
	// 整包导出不会复核安全中心的异常登录权限，两类日志均保留普通登录记录，排除异常原因。
	"shared.sys_login_log": {
		"device_hash":  "backup.export_stripped_login_device_hash",
		"alert_reason": "backup.export_stripped_login_alert_reason",
	},
	"shared.tenant_member_login_log": {
		"device_hash":  "backup.export_stripped_member_login_device_hash",
		"alert_reason": "backup.export_stripped_login_alert_reason",
	},
	"shared.open_api_token":                  {"secret_hash": "backup.export_stripped_open_api_token_secret_hash"},
	"shared.agent_node":                      {"secret_hash": "backup.export_stripped_agent_node_credential_hash"},
	"shared.agent_enrollment_ticket":         {"token_hash": "backup.export_stripped_agent_enrollment_token_hash"},
	"shared.agent_certificate_authority":     {"private_key_ciphertext": "backup.export_stripped_agent_ca_private_key"},
	"shared.agent_configuration":             {"settings": "backup.export_stripped_agent_configuration_settings"},
	"shared.notification_channel":            {"settings": "backup.export_stripped_notification_channel_settings"},
	"shared.notification_delivery":           {"payload": "backup.export_stripped_notification_delivery_payload"},
	"shared.admin_identity_source":           {"settings": "backup.export_stripped_identity_source_settings"},
	"shared.admin_identity_ticket":           {"state_hash": "backup.export_stripped_identity_ticket_state_hash", "browser_hash": "backup.export_stripped_identity_ticket_browser_hash", "payload": "backup.export_stripped_identity_ticket_payload"},
	"shared.admin_identity_sync_run":         {"snapshot": "backup.export_stripped_identity_sync_snapshot"},
	"shared.admin_external_identity":         {"snapshot": "backup.export_stripped_external_identity_snapshot"},
	"shared.job_definition":                  {"secret_params": "backup.export_stripped_job_secret_params"},
	"shared.job_execution":                   {"trigger_params": "backup.export_stripped_job_trigger_params"},
	"shared.job_alert_rule":                  {"receivers": "backup.export_stripped_alert_receivers"},
	"shared.job_alert_event":                 {"receiver": "backup.export_stripped_alert_receivers"},
	"shared.monitor_alert_rule":              {"receivers": "backup.export_stripped_alert_receivers"},
	"shared.monitor_alert_delivery":          {"receiver_ciphertext": "backup.export_stripped_alert_receivers"},
	"shared.tenant_member_identity":          {"credential_cipher": "backup.export_stripped_member_identity_credential"},
	"shared.tenant_member_oauth_provider":    {"credentials_cipher": "backup.export_stripped_oauth_provider_credentials"},
	"shared.tenant_member_oauth_revoke_task": {"credential_cipher": "backup.export_stripped_oauth_revoke_credential"},
	"shared.tenant_member_oauth_flow": {
		"private_cipher":       "backup.export_stripped_oauth_flow_private_data",
		"completion_challenge": "backup.export_stripped_oauth_flow_completion_challenge",
		"browser_hash":         "backup.export_stripped_oauth_flow_browser_hash",
		"entry_hash":           "backup.export_stripped_oauth_flow_entry_hash",
		"result_hash":          "backup.export_stripped_oauth_flow_result_hash",
		"session_hash":         "backup.export_stripped_oauth_flow_session_hash",
		"state_hash":           "backup.export_stripped_oauth_flow_state_hash",
	},
	"shared.tenant_member_operation_grant": {"proof_hash": "backup.export_stripped_member_grant_proof_hash", "session_hash": "backup.export_stripped_member_grant_session_hash", "target_hash": "backup.export_stripped_member_grant_target_hash"},
	"shared.tenant_member_phone_identity":  {"phone_cipher": "backup.export_stripped_member_phone_cipher", "phone_hash": "backup.export_stripped_member_phone_hash"},
	"shared.tenant_member_qr_session":      {"completion_challenge": "backup.export_stripped_qr_completion_challenge", "poll_proof_hash": "backup.export_stripped_qr_poll_proof_hash", "scan_ticket_hash": "backup.export_stripped_qr_scan_ticket_hash"},
	"shared.tenant_member_sms_challenge": {
		"browser_challenge": "backup.export_stripped_sms_challenge_browser",
		"operation_hash":    "backup.export_stripped_sms_challenge_operation_hash",
		"phone_cipher":      "backup.export_stripped_sms_challenge_phone_cipher",
		"phone_hash":        "backup.export_stripped_sms_challenge_phone_hash",
		"session_hash":      "backup.export_stripped_sms_challenge_session_hash",
		"code_mac":          "backup.export_stripped_sms_challenge_code_mac",
	},
	"shared.sms_send_log":       {"phone_hash": "backup.export_stripped_sms_log_phone_hash"},
	"shared.log_forward_target": {"secret_ciphertext": "backup.export_stripped_log_forward_secret"},
}

// tenantDataExportAllowedColumns 是名字命中上面的规则、但内容不是秘密的列（表 → 列 → 保留原因），导出时原样保留。
var tenantDataExportAllowedColumns = map[string]map[string]string{
	"shared.admin_notice": {"source_key": "公告来源编码", "delivery_settings": "公告投递渠道和短信模板变量"},
	"shared.admin_user": {
		"mfa_enabled_at":     "启用两步验证的时间",
		"mfa_last_used_step": "两步验证防重放计数",
		"mfa_required":       "账号验证要求", "phone_verified_at": "手机验证时间", "email_verified_at": "邮箱验证时间",
		"password_change_request_id": "管理员发起的下次登录改密要求编号",
		"must_change_password":       "是否须修改密码的标志",
		"password_changed_at":        "最近设置密码的时间",
	},
	"shared.tenant_member":                   {"mfa_required": "账号验证要求", "password_change_request_id": "下次登录改密要求编号", "must_change_password": "初始密码限制", "password_changed_at": "上次设置密码时间", "locked_until": "锁定截止时间", "mfa_enabled_at": "启用两步验证的时间", "mfa_last_used_step": "两步验证防重放计数"},
	"shared.agent_node":                      {"token_id": "节点凭据的公开编号", "credential_expires_at": "节点凭据到期时间"},
	"shared.cms_article":                     {"seo_keywords": "页面关键词"},
	"shared.config_instance":                 {"key_id": "客户端访问凭据的公开编号", "release_key": "配置发布编号"},
	"shared.config_item":                     {"key": "配置项名称（密文配置项的值另外置空）", "is_secret": "是否密文配置项的标志"},
	"shared.config_release":                  {"release_key": "配置发布编号"},
	"shared.diagnostic_capture":              {"error_key": "诊断采集失败原因的翻译编码"},
	"shared.sys_attachment_chunk_upload":     {"merge_token": "大文件合并的服务器编号，不是凭据"},
	"shared.flow_event":                      {"request_hash": "流程请求幂等摘要", "request_key": "流程请求幂等键"},
	"shared.flow_instance":                   {"business_key": "流程业务编号", "request_hash": "流程请求幂等摘要", "request_key": "流程请求幂等键"},
	"shared.job_alert_event":                 {"dedupe_key": "告警去重键"},
	"shared.job_execution":                   {"trigger_key": "任务触发去重键"},
	"shared.job_execution_attempt":           {"lease_token": "已结束执行的租约编号，不能用于访问"},
	"shared.log_forward_target":              {"settings": "外发目标的地址、topic、索引和用户名，密钥另存在 secret_ciphertext"},
	"shared.monitor_alert_incident":          {"dedupe_key": "告警去重键"},
	"shared.open_api_registration":           {"public_key": "开放接口的公开访问编号"},
	"shared.open_api_token":                  {"token_key": "令牌的公开编号，不含密钥"},
	"shared.open_api_call_log":               {"token_key": "调用所用令牌的公开编号，不含密钥"},
	"shared.sms_template":                    {"signature": "短信签名名称"},
	"shared.sys_config":                      {"key": "系统参数名"},
	"shared.sys_config_change":               {"config_key": "系统参数名"},
	"shared.tenant_member_oauth_revoke_task": {"idempotency_key": "撤销任务幂等键"},
	"shared.tenant_member_phone_identity":    {"hash_key_version": "手机号哈希密钥版本号"},
	"shared.tenant_member_sms_challenge":     {"key_version": "加密密钥版本号"},
}

// redactDataExportRow 剔除一行里的密钥列（tenantDataExportStrippedColumns），把密文配置项的值置空，返回写进导出文件的一行。
// 两者都不涉及的表原样返回，不解析。
func redactDataExportRow(qualified string, line []byte) ([]byte, error) {
	stripped := tenantDataExportStrippedColumns[qualified]
	if len(stripped) == 0 && !dataExportRedactsValues(qualified) {
		return line, nil
	}
	var row map[string]json.RawMessage
	if err := json.Unmarshal(line, &row); err != nil {
		return nil, gerror.Wrapf(err, "解析 %s 失败", qualified)
	}
	for column := range stripped {
		delete(row, column)
	}
	if err := redactDataExportSecretValues(qualified, row); err != nil {
		return nil, gerror.Wrapf(err, "处理 %s 失败", qualified)
	}
	return json.Marshal(row)
}

// dataExportRedactsValues 判断一张表有没有要置空的密文值（redactDataExportSecretValues）。
func dataExportRedactsValues(qualified string) bool {
	return qualified == "shared.config_item" || qualified == "shared.config_release"
}

var dataExportBlankValue = json.RawMessage(`""`)

// redactDataExportSecretValues 处理按行判断的密文：配置中心的密文配置项保存的是密文值，发布快照里也带着这些密文。
func redactDataExportSecretValues(qualified string, row map[string]json.RawMessage) error {
	switch qualified {
	case "shared.config_item":
		if string(bytes.TrimSpace(row["is_secret"])) == "true" {
			row["value"] = dataExportBlankValue
		}
	case "shared.config_release":
		snapshot, ok := row["snapshot"]
		if !ok || string(bytes.TrimSpace(snapshot)) == "null" {
			return nil
		}
		redacted, err := redactConfigReleaseSnapshot(snapshot)
		if err != nil {
			return err
		}
		row["snapshot"] = redacted
	}
	return nil
}

func redactConfigReleaseSnapshot(raw json.RawMessage) (json.RawMessage, error) {
	var items map[string]map[string]json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	for key, item := range items {
		if string(bytes.TrimSpace(item["secret"])) != "true" {
			continue
		}
		next := make(map[string]json.RawMessage, len(item))
		for field, value := range item {
			next[field] = value
		}
		next["value"] = dataExportBlankValue
		items[key] = next
	}
	return json.Marshal(items)
}
