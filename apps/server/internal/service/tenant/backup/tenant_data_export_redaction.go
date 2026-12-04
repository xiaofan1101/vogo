package backup

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
)

// tenantDataExportSecretColumnPattern 匹配名字像口令、密钥、令牌、哈希、密文、凭据的列。导出范围内命中的每一列
// 都必须在下面的剔除清单或放行清单里（守卫测试 TestDataExportClassifiesEverySecretLookingColumnPostgres）。
var tenantDataExportSecretColumnPattern = regexp.MustCompile(`password|passwd|secret|cipher|token|hash|key|recovery|credential|settings|private|salt|mfa|otp|challenge|proof|nonce|signature|(^|_)mac($|_)`)

// tenantDataExportStrippedColumns 是导出时整列删除的列（表 → 列 → 原因），原因写进导出包的说明文件。
// 剔除的是登录凭据、密钥、密文和只用于防重放、防伪造的哈希：租户拿到也无法使用，泄露却会扩大风险。
var tenantDataExportStrippedColumns = map[string]map[string]string{
	"public.tenant_payment": {"raw_payload": "支付渠道回调原文，含平台商户信息和签名"},
	"shared.admin_user": {
		"password":           "登录密码哈希",
		"password_history":   "历史密码哈希",
		"mfa_secret":         "两步验证密钥",
		"mfa_recovery_codes": "两步验证恢复码",
	},
	"shared.tenant_member": {
		"password":           "会员登录密码哈希",
		"password_history":   "会员历史密码哈希",
		"mfa_secret":         "会员两步验证密钥",
		"mfa_recovery_codes": "会员两步验证恢复码",
	},
	"shared.sys_login_log":                   {"device_hash": "登录设备标识哈希"},
	"shared.tenant_member_login_log":         {"device_hash": "会员登录设备标识哈希"},
	"shared.open_api_token":                  {"secret_hash": "开放接口令牌密钥哈希"},
	"shared.agent_node":                      {"secret_hash": "执行节点凭据哈希"},
	"shared.agent_enrollment_ticket":         {"token_hash": "执行节点注册令牌哈希"},
	"shared.agent_certificate_authority":     {"private_key_ciphertext": "执行节点 CA 私钥密文"},
	"shared.agent_configuration":             {"settings": "执行节点配置，含加密保存的密钥"},
	"shared.notification_channel":            {"settings": "通知渠道配置，含服务商密钥"},
	"shared.notification_delivery":           {"payload": "通知投递内容密文"},
	"shared.admin_identity_source":           {"settings": "身份源连接配置，含客户端密钥和证书"},
	"shared.admin_identity_ticket":           {"state_hash": "登录流程防伪哈希", "browser_hash": "登录流程浏览器绑定哈希", "payload": "登录流程临时数据"},
	"shared.admin_identity_sync_run":         {"snapshot": "身份源同步原始快照"},
	"shared.admin_external_identity":         {"snapshot": "外部身份原始资料快照"},
	"shared.job_definition":                  {"handler_params": "任务参数密文"},
	"shared.job_execution":                   {"trigger_params": "触发参数密文", "definition_snapshot": "任务定义快照，含参数密文"},
	"shared.job_alert_rule":                  {"receivers": "告警接收人密文"},
	"shared.job_alert_event":                 {"receiver": "告警接收人密文"},
	"shared.monitor_alert_rule":              {"receivers": "告警接收人密文"},
	"shared.monitor_alert_delivery":          {"receiver_ciphertext": "告警接收人密文"},
	"shared.tenant_member_identity":          {"credential_cipher": "第三方登录凭据密文"},
	"shared.tenant_member_oauth_provider":    {"credentials_cipher": "第三方登录应用密钥密文"},
	"shared.tenant_member_oauth_revoke_task": {"credential_cipher": "第三方授权撤销凭据密文"},
	"shared.tenant_member_oauth_flow": {
		"private_cipher":       "第三方登录流程私密数据密文",
		"completion_challenge": "第三方登录流程完成校验值",
		"browser_hash":         "第三方登录流程浏览器绑定哈希",
		"entry_hash":           "第三方登录流程入口哈希",
		"result_hash":          "第三方登录流程结果哈希",
		"session_hash":         "第三方登录流程会话哈希",
		"state_hash":           "第三方登录流程防伪哈希",
	},
	"shared.tenant_member_operation_grant": {"proof_hash": "会员敏感操作授权凭证哈希", "session_hash": "会员敏感操作会话哈希", "target_hash": "会员敏感操作目标哈希"},
	"shared.tenant_member_phone_identity":  {"phone_cipher": "会员手机号密文", "phone_hash": "会员手机号查找哈希"},
	"shared.tenant_member_qr_session":      {"completion_challenge": "扫码登录完成校验值", "poll_proof_hash": "扫码登录轮询凭证哈希", "scan_ticket_hash": "扫码登录票据哈希"},
	"shared.tenant_member_sms_challenge": {
		"browser_challenge": "短信验证浏览器校验值",
		"operation_hash":    "短信验证操作哈希",
		"phone_cipher":      "短信验证手机号密文",
		"phone_hash":        "短信验证手机号查找哈希",
		"session_hash":      "短信验证会话哈希",
		"code_mac":          "短信验证码校验值",
	},
	"shared.sms_send_log": {"phone_hash": "短信手机号查找哈希（已另存脱敏手机号）"},
}

// tenantDataExportAllowedColumns 是名字命中上面的规则、但内容不是秘密的列（表 → 列 → 保留原因），导出时原样保留。
var tenantDataExportAllowedColumns = map[string]map[string]string{
	"shared.admin_notice":                    {"source_key": "公告来源编码", "delivery_settings": "公告投递渠道和短信模板变量"},
	"shared.admin_user":                      {"mfa_enabled_at": "启用两步验证的时间", "mfa_last_used_step": "两步验证防重放计数", "must_change_password": "是否须修改密码的标志", "password_changed_at": "最近设置密码的时间"},
	"shared.tenant_member":                   {"mfa_enabled_at": "启用两步验证的时间", "mfa_last_used_step": "两步验证防重放计数"},
	"shared.agent_node":                      {"token_id": "节点凭据的公开编号", "credential_expires_at": "节点凭据到期时间"},
	"shared.cms_article":                     {"seo_keywords": "页面关键词"},
	"shared.config_instance":                 {"key_id": "客户端访问凭据的公开编号", "release_key": "配置发布编号"},
	"shared.config_item":                     {"key": "配置项名称（密文配置项的值另外置空）", "is_secret": "是否密文配置项的标志"},
	"shared.config_release":                  {"release_key": "配置发布编号"},
	"shared.flow_event":                      {"request_hash": "流程请求幂等摘要", "request_key": "流程请求幂等键"},
	"shared.flow_instance":                   {"business_key": "流程业务编号", "request_hash": "流程请求幂等摘要", "request_key": "流程请求幂等键"},
	"shared.job_alert_event":                 {"dedupe_key": "告警去重键"},
	"shared.job_execution":                   {"trigger_key": "任务触发去重键"},
	"shared.job_execution_attempt":           {"lease_token": "已结束执行的租约编号，不能用于访问"},
	"shared.monitor_alert_incident":          {"dedupe_key": "告警去重键"},
	"shared.open_api_registration":           {"public_key": "开放接口的公开访问编号"},
	"shared.open_api_token":                  {"token_key": "令牌的公开编号，不含密钥"},
	"shared.sms_template":                    {"signature": "短信签名名称"},
	"shared.sys_config":                      {"key": "系统参数名"},
	"shared.sys_config_change":               {"config_key": "系统参数名"},
	"shared.tenant_member_oauth_revoke_task": {"idempotency_key": "撤销任务幂等键"},
	"shared.tenant_member_phone_identity":    {"hash_key_version": "手机号哈希密钥版本号"},
	"shared.tenant_member_sms_challenge":     {"key_version": "加密密钥版本号"},
}

// redactDataExportTable 把快照里一张表的 JSON 解成行，删去剔除清单里的列，并把密文配置值置空。
// 快照里租户本身是一个对象，这里统一成一行的数组。
func redactDataExportTable(qualified string, raw json.RawMessage) ([]map[string]json.RawMessage, error) {
	rows, err := decodeDataExportRows(raw)
	if err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", qualified, err)
	}
	stripped := tenantDataExportStrippedColumns[qualified]
	redacted := make([]map[string]json.RawMessage, 0, len(rows))
	for _, row := range rows {
		next := make(map[string]json.RawMessage, len(row))
		for column, value := range row {
			if _, drop := stripped[column]; !drop {
				next[column] = value
			}
		}
		if err := redactDataExportSecretValues(qualified, next); err != nil {
			return nil, fmt.Errorf("处理 %s 失败: %w", qualified, err)
		}
		redacted = append(redacted, next)
	}
	return redacted, nil
}

func decodeDataExportRows(raw json.RawMessage) ([]map[string]json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var row map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &row); err != nil {
			return nil, err
		}
		return []map[string]json.RawMessage{row}, nil
	}
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &rows); err != nil {
		return nil, err
	}
	return rows, nil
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
