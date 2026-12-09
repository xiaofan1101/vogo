package jobcenter

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/safelog"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/utility/viewtime"
)

func (s *Service) AlertEventList(ctx context.Context, input jobmodel.AlertEventListInput) (*jobmodel.AlertEventListOutput, error) {
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobAlertEvent.Ctx(ctx).As("event").
		InnerJoin("job_execution e", "e.id=event.execution_id AND e.tenant_id=event.tenant_id AND e.deleted_at IS NULL").
		LeftJoin("job_alert_rule rule", "rule.id=event.rule_id AND rule.tenant_id=event.tenant_id AND rule.deleted_at IS NULL").
		Where("event.tenant_id", tenantId).Where("event.deleted_at IS NULL")
	var err error
	model, err = applyExecutionSnapshotDataScope(ctx, model, "e")
	if err != nil {
		return nil, err
	}
	if input.RuleId > 0 {
		model = model.Where("event.rule_id", input.RuleId)
	}
	if input.JobId > 0 {
		model = model.Where("event.job_id", input.JobId)
	}
	if input.ExecutionId > 0 {
		model = model.Where("event.execution_id", input.ExecutionId)
	}
	if input.Channel != "" {
		model = model.Where("event.channel", input.Channel)
	}
	if input.Status != "" {
		model = model.Where("event.status", input.Status)
	}
	total, err := model.Clone().Count()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Id           int64       `json:"id"`
		RuleId       int64       `json:"rule_id"`
		RuleName     string      `json:"rule_name"`
		JobId        int64       `json:"job_id"`
		JobCode      string      `json:"job_code"`
		JobName      string      `json:"job_name"`
		ExecutionId  int64       `json:"execution_id"`
		EventType    string      `json:"event_type"`
		Channel      string      `json:"channel"`
		Receiver     string      `json:"receiver"`
		Status       string      `json:"status"`
		RetryCount   int         `json:"retry_count"`
		ScheduledAt  *gtime.Time `json:"scheduled_at"`
		SentAt       *gtime.Time `json:"sent_at"`
		ErrorMessage string      `json:"error_message"`
		TextParams   string      `json:"text_params"`
		CreatedAt    *gtime.Time `json:"created_at"`
	}
	err = model.Fields(`event.id,event.rule_id,COALESCE(rule.name,'') AS rule_name,event.job_id,e.job_code,e.job_name,
		event.execution_id,event.event_type,event.channel,event.receiver,event.status,event.retry_count,event.scheduled_at,
		event.sent_at,event.error_message,event.text_params,event.created_at`).
		Order("event.created_at DESC,event.id DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows)
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.AlertEventItem, 0, len(rows))
	if len(rows) == 0 {
		return &jobmodel.AlertEventListOutput{Items: items, Total: total}, nil
	}
	for _, row := range rows {
		receiver, decryptErr := displayAlertEventReceiver(ctx, tenantId, row.Id, row.Channel, row.Receiver)
		if decryptErr != nil {
			return nil, decryptErr
		}
		items = append(items, jobmodel.AlertEventItem{
			Id: row.Id, RuleId: row.RuleId, RuleName: row.RuleName, JobId: row.JobId, JobCode: row.JobCode, JobName: row.JobName,
			ExecutionId: row.ExecutionId, EventType: row.EventType, Channel: row.Channel, Receiver: receiver,
			Status: row.Status, RetryCount: row.RetryCount, ScheduledAt: viewtime.Format(row.ScheduledAt), SentAt: viewtime.Format(row.SentAt),
			ErrorMessage: alertEventErrorText(ctx, row.ErrorMessage, row.TextParams), CreatedAt: viewtime.Format(row.CreatedAt),
		})
	}
	return &jobmodel.AlertEventListOutput{Items: items, Total: total}, nil
}

func (s *Service) AlertEventRetry(ctx context.Context, id int64) error {
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobAlertEvent.Ctx(ctx).As("event").
		InnerJoin("job_execution e", "e.id=event.execution_id AND e.tenant_id=event.tenant_id AND e.deleted_at IS NULL").
		Where("event.tenant_id", tenantId).Where("event.id", id).Where("event.deleted_at IS NULL")
	var err error
	model, err = applyExecutionSnapshotDataScope(ctx, model, "e")
	if err != nil {
		return err
	}
	var event struct {
		Id          int64  `json:"id"`
		Status      string `json:"status"`
		RuleId      int64  `json:"rule_id"`
		Channel     string `json:"channel"`
		Fingerprint string `json:"fingerprint"`
	}
	if err = optionalScanError(model.Fields("event.id,event.status,event.rule_id,event.channel,COALESCE(event.payload->>'receiverFingerprint','') AS fingerprint").Scan(&event)); err != nil {
		return err
	}
	if event.Id == 0 {
		return permissionError("job.alert_event_not_found_or_forbidden")
	}
	if event.Status != alertStatusFailed {
		return businessError("job.alert_event_retry_failed_only")
	}
	// 重试要求规则仍在、仍启用、在操作人的规则管理范围内，且接收人还在规则里：删除、停用规则或移除接收人后旧事件不再外发。
	rule, err := ensureAlertRuleAccess(ctx, event.RuleId)
	if err != nil {
		return err
	}
	if rule.Status != jobmodel.StatusEnabled {
		return businessError("job.alert_rule_disabled_cannot_retry")
	}
	targets, err := alertRuleTargets(ctx, *rule)
	if err != nil {
		return err
	}
	if event.Channel != targets.Channel || !slices.Contains(targets.Fingerprints, event.Fingerprint) {
		return businessError("job.alert_receiver_removed_cannot_retry")
	}
	result, err := dao.JobAlertEvent.Ctx(ctx).
		Where(do.JobAlertEvent{Id: id, TenantId: tenantId, Status: alertStatusFailed}).
		Data(do.JobAlertEvent{Status: alertStatusQueued, RetryCount: 0, ScheduledAt: gtime.Now(), ErrorMessage: "", TextParams: i18n.ParamsJSON(nil), UpdatedBy: userIdFromContext(ctx)}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return businessError("job.alert_event_status_changed")
	}
	return nil
}

func (s *Service) AlertEventCancel(ctx context.Context, id int64) error {
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobAlertEvent.Ctx(ctx).As("event").
		InnerJoin("job_execution e", "e.id=event.execution_id AND e.tenant_id=event.tenant_id AND e.deleted_at IS NULL").
		Where("event.tenant_id", tenantId).Where("event.id", id).Where("event.deleted_at IS NULL")
	var err error
	model, err = applyExecutionSnapshotDataScope(ctx, model, "e")
	if err != nil {
		return err
	}
	var event struct {
		Id     int64  `json:"id"`
		Status string `json:"status"`
	}
	if err = optionalScanError(model.Fields("event.id,event.status").Scan(&event)); err != nil {
		return err
	}
	if event.Id == 0 {
		return permissionError("job.alert_event_not_found_or_forbidden")
	}
	if event.Status != alertStatusQueued && event.Status != alertStatusSending {
		return businessError("job.alert_event_cancel_pending_only")
	}
	result, err := dao.JobAlertEvent.Ctx(ctx).
		Where(do.JobAlertEvent{Id: id, TenantId: tenantId}).WhereIn("status", []string{alertStatusQueued, alertStatusSending}).
		Data(do.JobAlertEvent{Status: alertStatusCancelled, ErrorMessage: alertReasonCancelledByAdmin, TextParams: i18n.ParamsJSON(nil), UpdatedBy: userIdFromContext(ctx)}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return businessError("job.alert_event_status_changed")
	}
	return nil
}

func displayAlertEventReceiver(ctx context.Context, tenantId string, eventId int64, channel, stored string) (string, error) {
	receiver, err := envelope.DecryptText(ctx, tenantId, eventId, PurposeAlertEventReceiver, stored)
	if err != nil {
		return "", err
	}
	receiver = strings.TrimSpace(receiver)
	if channel == alertChannelEmail {
		parts := strings.Split(receiver, "@")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return "***", nil
		}
		first := []rune(parts[0])[0]
		return string(first) + "***@" + parts[1], nil
	}
	if channel == alertChannelWebhook {
		parsed, parseErr := url.Parse(receiver)
		if parseErr != nil || parsed.Scheme != "https" || parsed.Host == "" {
			return "***", nil
		}
		return parsed.Scheme + "://" + parsed.Host + "/***", nil
	}
	return "***", nil
}

// alertEventErrorText 按查看人的语言渲染投递记录的原因：error_message 存编码，text_params 存参数。
// 系统原因是登记过的编码，照常渲染；其中不翻译的原文（第三方报错、没登记的值）过长、多行或可能带地址、凭据时，
// 整条换成「告警发送失败」，不把这类文字返回给页面。
func alertEventErrorText(ctx context.Context, key, rawParams string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	params := i18n.DecodeParams(rawParams)
	if !alertErrorRawTextSafe(i18n.Message{Key: key, Params: params}) {
		return i18n.T(ctx, alertReasonDeliveryFailed, nil)
	}
	return i18n.Text(i18n.FromContext(ctx), key, params)
}

// alertErrorRawTextSafe 检查原因里不翻译的原文：没登记的编码本身，以及 safelog.RawTextKey 的 text 参数（含嵌套的原因）。
func alertErrorRawTextSafe(message i18n.Message) bool {
	if !i18n.Has(message.Key) {
		return safeRawAlertError(message.Key)
	}
	for name, value := range message.Params {
		switch typed := value.(type) {
		case i18n.Message:
			if !alertErrorRawTextSafe(typed) {
				return false
			}
		case i18n.List:
			for _, item := range typed {
				if nested, ok := item.(i18n.Message); ok && !alertErrorRawTextSafe(nested) {
					return false
				}
			}
		default:
			if message.Key == safelog.RawTextKey && name == "text" && !safeRawAlertError(fmt.Sprint(typed)) {
				return false
			}
		}
	}
	return true
}

func safeRawAlertError(text string) bool {
	if len([]rune(text)) > maxAlertErrorRunes || strings.ContainsAny(text, "\r\n@") {
		return false
	}
	lower := strings.ToLower(text)
	for _, unsafe := range []string{"http://", "https://", "authorization", "bearer ", "token", "secret", "password", "cookie", "api_key", "apikey", "key="} {
		if strings.Contains(lower, unsafe) {
			return false
		}
	}
	return true
}
