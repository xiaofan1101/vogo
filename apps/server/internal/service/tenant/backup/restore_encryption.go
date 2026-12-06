package backup

import (
	"context"
	"fmt"

	"vogo/internal/security/envelope"
	"vogo/internal/service/agentmanager"
	"vogo/internal/service/configcenter"
	"vogo/internal/service/jobcenter"
	logforwardservice "vogo/internal/service/logforward"
	notificationchannel "vogo/internal/service/notification/channel"
	systemservice "vogo/internal/service/system"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/snapshot"
)

// 恢复到新租户时重新加密：存数据库的信封绑定租户和对象编号，先按源租户和原编号解开（在改写编号之前），
// 改写编号后再按新租户和新编号加密，源租户的密文在新租户里解不开。

// restoreSealedObject 是整列存 {"$vogoEncrypted": 信封}、对象编号是本行 id 的字段。
type restoreSealedObject struct {
	column  string
	purpose string
	// optional 表示空对象是合法值（例如只用于登录的外部身份没有员工资料），原样保留。
	optional bool
}

var restoreSealedObjects = map[string]restoreSealedObject{
	"admin_external_identity": {column: "snapshot", purpose: systemservice.IdentityEmployeePurpose, optional: true},
	"admin_identity_source":   {column: "settings", purpose: systemservice.IdentityConfigPurpose},
	"admin_identity_sync_run": {column: "snapshot", purpose: systemservice.IdentitySnapshotPurpose},
	"notification_channel":    {column: "settings", purpose: notificationchannel.NotificationChannelPurpose},
	"notification_delivery":   {column: "payload", purpose: notificationchannel.NotificationPayloadPurpose},
	"job_definition":          {column: "handler_params", purpose: jobcenter.PurposeJobHandlerParams},
}

func (r *tenantRestoreRewriter) decryptSourceSensitivePayloads(ctx context.Context, table string, rows []map[string]interface{}) error {
	for _, row := range rows {
		if err := r.decryptSourceRow(ctx, table, row); err != nil {
			return fmt.Errorf("decrypt source %s %d: %w", table, snapshot.RestoreInt64(row["id"]), err)
		}
	}
	return nil
}

func (r *tenantRestoreRewriter) decryptSourceRow(ctx context.Context, table string, row map[string]interface{}) error {
	entityID := snapshot.RestoreInt64(row["id"])
	if field, ok := restoreSealedObjects[table]; ok {
		return r.openObject(ctx, row, field, entityID)
	}
	switch table {
	case "agent_certificate_authority":
		sealed, ok := envelope.JSONEnvelope(snapshot.RestoreJSONObject(row["private_key_ciphertext"]))
		if !ok {
			return envelope.ErrMalformed
		}
		plain, err := envelope.Decrypt(ctx, sealed, restoreCAPrivateKeyBinding(r.oldTenantId, entityID))
		if err != nil {
			return err
		}
		row["private_key_ciphertext"] = string(plain)
	case "job_execution":
		jobID := snapshot.RestoreInt64(row["job_id"])
		definition := snapshot.RestoreJSONObject(row["definition_snapshot"])
		if err := r.openObject(ctx, definition, restoreSealedObject{column: "handlerParams", purpose: jobcenter.PurposeExecutionHandlerParams}, jobID); err != nil {
			return err
		}
		row["definition_snapshot"] = definition
		return r.openObject(ctx, row, restoreSealedObject{column: "trigger_params", purpose: jobcenter.PurposeTriggerParams}, jobID)
	case "job_alert_rule":
		receivers := snapshot.RestoreStringSlice(row["receivers"])
		for index, stored := range receivers {
			plain, err := envelope.DecryptText(ctx, r.oldTenantId, entityID, jobcenter.PurposeAlertRuleReceiver, stored)
			if err != nil {
				return err
			}
			receivers[index] = plain
		}
		row["receivers"] = receivers
	case "job_alert_event":
		plain, err := envelope.DecryptText(ctx, r.oldTenantId, entityID, jobcenter.PurposeAlertEventReceiver, snapshot.StringFromJSON(row["receiver"]))
		if err != nil {
			return err
		}
		row["receiver"] = plain
	case "log_forward_target":
		if sealed := snapshot.StringFromJSON(row["secret_ciphertext"]); sealed != "" {
			plain, err := envelope.DecryptText(ctx, r.oldTenantId, entityID, logforwardservice.SecretPurpose, sealed)
			if err != nil {
				return err
			}
			row["secret_ciphertext"] = plain
		}
	}
	return nil
}

func (r *tenantRestoreRewriter) encryptTargetSensitivePayloads(ctx context.Context, table string, rows []map[string]interface{}) error {
	for _, row := range rows {
		if err := r.encryptTargetRow(ctx, table, row); err != nil {
			return err
		}
	}
	return nil
}

func (r *tenantRestoreRewriter) encryptTargetRow(ctx context.Context, table string, row map[string]interface{}) error {
	entityID := snapshot.RestoreInt64(row["id"])
	if field, ok := restoreSealedObjects[table]; ok {
		return r.sealObject(ctx, row, field, entityID)
	}
	switch table {
	case "agent_certificate_authority":
		sealed, err := envelope.Encrypt(ctx, []byte(snapshot.StringFromJSON(row["private_key_ciphertext"])), restoreCAPrivateKeyBinding(r.newTenantId, entityID))
		if err != nil {
			return err
		}
		row["private_key_ciphertext"] = map[string]any{envelope.JSONKey: sealed}
	case "job_execution":
		jobID := snapshot.RestoreInt64(row["job_id"])
		definition := snapshot.RestoreJSONObject(row["definition_snapshot"])
		if err := r.sealObject(ctx, definition, restoreSealedObject{column: "handlerParams", purpose: jobcenter.PurposeExecutionHandlerParams}, jobID); err != nil {
			return err
		}
		row["definition_snapshot"] = definition
		return r.sealObject(ctx, row, restoreSealedObject{column: "trigger_params", purpose: jobcenter.PurposeTriggerParams}, jobID)
	case "job_alert_rule":
		receivers := snapshot.RestoreStringSlice(row["receivers"])
		for index, receiver := range receivers {
			sealed, err := envelope.EncryptText(ctx, r.newTenantId, entityID, jobcenter.PurposeAlertRuleReceiver, receiver)
			if err != nil {
				return err
			}
			receivers[index] = sealed
		}
		row["receivers"] = receivers
	case "job_alert_event":
		return r.sealAlertEventReceiver(ctx, row, entityID)
	case "log_forward_target":
		if plain := snapshot.StringFromJSON(row["secret_ciphertext"]); plain != "" {
			sealed, err := envelope.EncryptText(ctx, r.newTenantId, entityID, logforwardservice.SecretPurpose, plain)
			if err != nil {
				return err
			}
			row["secret_ciphertext"] = sealed
		}
	case "sys_config":
		return r.rebindTenantText(ctx, row, "value", systemconfig.SecretPurpose(snapshot.StringFromJSON(row["key"])))
	case "config_item":
		return r.rebindTenantText(ctx, row, "value", configcenter.ItemPurpose(snapshot.StringFromJSON(row["key"])))
	case "config_release":
		return r.rebindReleaseSnapshot(ctx, row)
	}
	return nil
}

// rebindTenantText 把只绑定租户和用途（对象编号为 0）的密文从源租户改绑到新租户；不是信封的值（普通配置）原样保留。
func (r *tenantRestoreRewriter) rebindTenantText(ctx context.Context, holder map[string]interface{}, column, purpose string) error {
	sealed := snapshot.StringFromJSON(holder[column])
	if !envelope.IsEnvelope(sealed) {
		return nil
	}
	plain, err := envelope.DecryptText(ctx, r.oldTenantId, 0, purpose, sealed)
	if err != nil {
		return fmt.Errorf("decrypt source %s: %w", purpose, err)
	}
	if holder[column], err = envelope.EncryptText(ctx, r.newTenantId, 0, purpose, plain); err != nil {
		return err
	}
	return nil
}

// rebindReleaseSnapshot 改绑配置发布快照里各敏感配置的密文（快照是 配置键 → {value, secret, ...}）。
func (r *tenantRestoreRewriter) rebindReleaseSnapshot(ctx context.Context, row map[string]interface{}) error {
	items := snapshot.RestoreJSONObject(row["snapshot"])
	for key, value := range items {
		item, ok := value.(map[string]interface{})
		if !ok {
			continue
		}
		if err := r.rebindTenantText(ctx, item, "value", configcenter.ItemPurpose(key)); err != nil {
			return err
		}
	}
	row["snapshot"] = items
	return nil
}

// sealAlertEventReceiver 按新租户加密告警事件的接收人；接收人指纹绑定租户和规则，去重键跟着换成新指纹。
func (r *tenantRestoreRewriter) sealAlertEventReceiver(ctx context.Context, row map[string]interface{}, entityID int64) error {
	receiver := snapshot.StringFromJSON(row["receiver"])
	sealed, err := envelope.EncryptText(ctx, r.newTenantId, entityID, jobcenter.PurposeAlertEventReceiver, receiver)
	if err != nil {
		return err
	}
	row["receiver"] = sealed
	ruleID := snapshot.RestoreInt64(row["rule_id"])
	fingerprint, err := jobcenter.AlertReceiverFingerprint(ctx, r.newTenantId, ruleID, snapshot.StringFromJSON(row["channel"]), receiver)
	if err != nil {
		return err
	}
	payload := snapshot.RestoreJSONObject(row["payload"])
	payload["receiverFingerprint"] = fingerprint
	row["payload"] = payload
	row["dedupe_key"] = fmt.Sprintf("execution:%d:%s:rule:%d:receiver:%s",
		snapshot.RestoreInt64(row["execution_id"]), snapshot.StringFromJSON(row["event_type"]), ruleID, fingerprint)
	return nil
}

// openObject 把 holder[field.column] 的信封换成解开后的对象。
func (r *tenantRestoreRewriter) openObject(ctx context.Context, holder map[string]interface{}, field restoreSealedObject, entityID int64) error {
	value := snapshot.RestoreJSONObject(holder[field.column])
	if field.optional && len(value) == 0 {
		return nil
	}
	plain, err := envelope.DecryptJSONObject(ctx, r.oldTenantId, entityID, field.purpose, value)
	if err != nil {
		return err
	}
	holder[field.column] = plain
	return nil
}

// sealObject 把 holder[field.column] 的对象按新租户加密成信封。
func (r *tenantRestoreRewriter) sealObject(ctx context.Context, holder map[string]interface{}, field restoreSealedObject, entityID int64) error {
	value := snapshot.RestoreJSONObject(holder[field.column])
	if field.optional && len(value) == 0 {
		return nil
	}
	sealed, err := envelope.EncryptJSONObject(ctx, r.newTenantId, entityID, field.purpose, value)
	if err != nil {
		return err
	}
	holder[field.column] = sealed
	return nil
}

func restoreCAPrivateKeyBinding(tenantID string, authorityID int64) envelope.Binding {
	return envelope.Binding{TenantID: tenantID, EntityID: authorityID, Purpose: agentmanager.PurposeCAPrivateKey}
}
