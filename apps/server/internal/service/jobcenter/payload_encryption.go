package jobcenter

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"vogo/internal/security/envelope"
)

// 任务中心存数据库的密文绑定的用途：同一份密文换了用途、租户或对象编号就解不开。
// 租户备份恢复到新租户时按同样的用途重新加密，所以导出。
const (
	// PurposeJobHandlerParams 是任务定义的处理参数（job_definition.handler_params），对象编号是任务编号。
	PurposeJobHandlerParams = "job_definition.handler_params"
	// PurposeExecutionHandlerParams 是执行快照里的处理参数（job_execution.definition_snapshot 的 handlerParams），对象编号是任务编号。
	PurposeExecutionHandlerParams = "job_execution.definition_snapshot.handler_params"
	// PurposeTriggerParams 是执行的触发参数（job_execution.trigger_params），对象编号是任务编号。
	PurposeTriggerParams = "job_execution.trigger_params"
	// PurposeAlertRuleReceiver 是告警规则的每个接收人（job_alert_rule.receivers 数组里的每一项），对象编号是规则编号。
	PurposeAlertRuleReceiver = "job_alert_rule.receivers"
	// PurposeAlertEventReceiver 是告警事件的接收人（job_alert_event.receiver），对象编号是事件编号。
	PurposeAlertEventReceiver = "job_alert_event.receiver"

	// alertReceiverFingerprintPurpose 是告警接收人指纹的签名用途。
	alertReceiverFingerprintPurpose = "alert.receiver_fingerprint"
)

func init() {
	for _, field := range []envelope.Field{
		{Table: "shared.job_definition", Column: "handler_params", JSON: true},
		{Table: "shared.job_execution", Column: "definition_snapshot", JSON: true},
		{Table: "shared.job_execution", Column: "trigger_params", JSON: true},
		{Table: "shared.job_alert_rule", Column: "receivers", JSON: true},
		{Table: "shared.job_alert_event", Column: "receiver"},
	} {
		envelope.RegisterField(field)
	}
}

// AlertReceiverFingerprint 返回告警接收人的指纹（十六进制 HMAC-SHA256）：同一租户、规则、渠道和接收人总是得到同一个值，
// 用于事件去重、冷却和判断接收人是否还在规则里，载荷和日志只存指纹、不存接收人原文。
// 两端空白不计；邮件地址不分大小写。没有配置加密主密钥时返回 envelope.ErrMasterKeyMissing。
func AlertReceiverFingerprint(ctx context.Context, tenantID string, ruleID int64, channel, receiver string) (string, error) {
	channel = strings.TrimSpace(channel)
	canonical := strings.TrimSpace(receiver)
	if strings.EqualFold(channel, alertChannelEmail) {
		canonical = strings.ToLower(canonical)
	}
	return envelope.MAC(ctx, alertReceiverFingerprintPurpose, tenantID, strconv.FormatInt(ruleID, 10), channel, canonical)
}

// payloadUndecryptable 表示密文本身解不开（被改动、绑定的对象不对或不是信封），重试也不会成功；
// 主密钥未配置、KMS 不可达等其他错误由调用方原样返回，等恢复后再处理。
func payloadUndecryptable(err error) bool {
	return errors.Is(err, envelope.ErrMalformed)
}
