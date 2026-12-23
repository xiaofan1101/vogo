package jobcenter

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/utility/viewtime"
)

// AlertEventList 是告警投递记录的页面列表。告警事件是流水表（一个租户可以有几百万条），总数先数到上限，真实总数由页面再请求一次。
// 先只在 job_alert_event 上按条件取出这一页的编号，再连执行表和规则表取这十几条的显示字段：直接连表分页时，
// 跳过的每一条也要连一次执行表，翻到深页要连上万次。
func (s *Service) AlertEventList(ctx context.Context, input jobmodel.AlertEventListInput) (*jobmodel.AlertEventListOutput, error) {
	ctx = pgmodel.WithCappedListTotal(ctx)
	tenantId := tenantIdFromContext(ctx)
	events, err := alertEventListFilter(ctx, tenantId, input)
	if err != nil {
		return nil, err
	}
	total, totalCapped, err := pgmodel.ListTotal(ctx, events)
	if err != nil {
		return nil, err
	}
	keys, err := pgmodel.LargePageKeys(events, "event.id", alertEventListOrder, pgmodel.ListPage{Page: input.Page, Size: input.PageSize, Total: total, TotalCapped: totalCapped})
	if err != nil {
		return nil, err
	}
	pageIds, err := keys.Array()
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.AlertEventItem, 0, len(pageIds))
	if len(pageIds) == 0 {
		return &jobmodel.AlertEventListOutput{Items: items, Total: total, TotalCapped: totalCapped}, nil
	}
	ids := make([]int64, 0, len(pageIds))
	for _, id := range pageIds {
		ids = append(ids, id.Int64())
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
		ReceiverName string      `json:"receiver_name"`
		CreatedAt    *gtime.Time `json:"created_at"`
	}
	err = dao.JobAlertEvent.Ctx(ctx).As("event").
		InnerJoin("job_execution e", "e.id=event.execution_id AND e.tenant_id=event.tenant_id").
		LeftJoin("job_alert_rule rule", "rule.id=event.rule_id AND rule.tenant_id=event.tenant_id AND rule.deleted_at IS NULL").
		Where("event.tenant_id", tenantId).WhereIn("event.id", ids).
		Fields(`event.id,event.rule_id,COALESCE(rule.name,'') AS rule_name,event.job_id,e.job_code,e.job_name,
		event.execution_id,event.event_type,event.channel,event.receiver,event.status,event.retry_count,event.scheduled_at,
		event.sent_at,event.error_message,event.text_params,event.created_at,COALESCE(event.payload->>'receiverName','') AS receiver_name`).
		Order(alertEventListOrder).Scan(&rows)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		receiver, decryptErr := displayAlertEventReceiver(ctx, tenantId, row.Id, row.Channel, row.Receiver)
		if decryptErr != nil {
			return nil, decryptErr
		}
		if row.Channel == alertChannelBot && row.ReceiverName != "" {
			receiver = row.ReceiverName
		}
		items = append(items, jobmodel.AlertEventItem{
			Id: row.Id, RuleId: row.RuleId, RuleName: row.RuleName, JobId: row.JobId, JobCode: row.JobCode, JobName: row.JobName,
			ExecutionId: row.ExecutionId, EventType: row.EventType, Channel: row.Channel, Receiver: receiver,
			Status: row.Status, RetryCount: row.RetryCount, ScheduledAt: viewtime.Format(row.ScheduledAt), SentAt: viewtime.Format(row.SentAt),
			ErrorMessage: alertEventErrorText(ctx, row.ErrorMessage, row.TextParams), CreatedAt: viewtime.Format(row.CreatedAt),
		})
	}
	return &jobmodel.AlertEventListOutput{Items: items, Total: total, TotalCapped: totalCapped}, nil
}

// alertEventListOrder 是告警投递记录列表的顺序，走 idx_job_alert_event_created (tenant_id, created_at DESC, id DESC)。
const alertEventListOrder = "event.created_at DESC,event.id DESC"

// alertEventListFilter 是告警投递记录列表的筛选，只查 job_alert_event。数据范围按所属执行的定义快照判断，写成 EXISTS
// 子查询；全部数据范围时不碰执行表：执行要等引用它的告警事件都清掉后才会删除（见 buildDeleteExpiredExecutionsSQL），
// 每条事件的执行都在，和连执行表筛出来的是同一批事件。
func alertEventListFilter(ctx context.Context, tenantId string, input jobmodel.AlertEventListInput) (*gdb.Model, error) {
	model := dao.JobAlertEvent.Ctx(ctx).As("event").Where("event.tenant_id", tenantId)
	scope, args, err := executionSnapshotDataScopeCondition(ctx, "e")
	if err != nil {
		return nil, err
	}
	if scope != "" {
		model = model.Where("EXISTS (SELECT 1 FROM job_execution e WHERE e.tenant_id=event.tenant_id AND e.id=event.execution_id AND "+scope+")", args...)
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
	return model, nil
}

func (s *Service) AlertEventRetry(ctx context.Context, id int64) error {
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobAlertEvent.Ctx(ctx).As("event").
		InnerJoin("job_execution e", "e.id=event.execution_id AND e.tenant_id=event.tenant_id").
		Where("event.tenant_id", tenantId).Where("event.id", id)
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
		Data(do.JobAlertEvent{Status: alertStatusQueued, RetryCount: 0, Retryable: true, ScheduledAt: gtime.Now(), ErrorMessage: "", TextParams: i18n.ParamsJSON(nil)}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return businessError("job.alert_event_status_changed")
	}
	return nil
}

func (s *Service) AlertEventCancel(ctx context.Context, ids []int64, pendingOnly bool) error {
	statuses, rejectKey := []string{alertStatusQueued}, "job.alert_event_cancel_queued_only"
	if len(ids) == 1 && !pendingOnly {
		statuses, rejectKey = append(statuses, alertStatusSending), "job.alert_event_cancel_pending_only"
	}
	return tenancy.Batch(ctx, ids, func(ctx context.Context, id int64) error {
		return cancelAlertEvent(ctx, id, statuses, rejectKey)
	})
}

func cancelAlertEvent(ctx context.Context, id int64, statuses []string, rejectKey string) error {
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobAlertEvent.Ctx(ctx).As("event").
		InnerJoin("job_execution e", "e.id=event.execution_id AND e.tenant_id=event.tenant_id").
		Where("event.tenant_id", tenantId).Where("event.id", id)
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
	if !slices.Contains(statuses, event.Status) {
		return businessError(rejectKey)
	}
	result, err := dao.JobAlertEvent.Ctx(ctx).
		Where(do.JobAlertEvent{Id: id, TenantId: tenantId}).WhereIn("status", statuses).
		Data(do.JobAlertEvent{Status: alertStatusCancelled, ErrorMessage: alertReasonCancelledByAdmin, TextParams: i18n.ParamsJSON(nil)}).Update()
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

func (s *Service) BatchAlertEventRetry(ctx context.Context, ids []int64) error {
	return tenancy.Batch(ctx, ids, s.AlertEventRetry)
}
