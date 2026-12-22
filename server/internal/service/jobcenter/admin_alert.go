package jobcenter

import (
	"context"
	"net"
	"net/url"
	"strings"
	"vogo/internal/library/inputerror"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	coreModel "vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/service/alertbot"
	"vogo/internal/service/alertmail"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

func (s *Service) AlertRuleList(ctx context.Context, input jobmodel.AlertRuleListInput) (*jobmodel.AlertRuleListOutput, error) {
	tenantId := tenantIdFromContext(ctx)
	model := dao.JobAlertRule.Ctx(ctx).As("r").LeftJoin("job_definition j", "j.id=r.job_id AND j.tenant_id=r.tenant_id AND j.deleted_at IS NULL").
		Where("r.tenant_id", tenantId).Where("r.deleted_at IS NULL")
	var err error
	model, err = applyJobDataScope(ctx, model, "j")
	if err != nil {
		return nil, err
	}
	if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
		model = model.Where(fieldpolicy.KeywordSQL(ctx, "r.name ILIKE ?"), pgmodel.LikeContains(keyword))
	}
	if input.JobId > 0 {
		model = model.Where("r.job_id", input.JobId)
	}
	if input.Status != "" {
		model = model.Where("r.status", input.Status)
	}
	total, err := model.Clone().Count()
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Id              int64       `json:"id"`
		Name            string      `json:"name"`
		JobId           int64       `json:"job_id"`
		JobName         string      `json:"job_name"`
		EventTypes      *gjson.Json `json:"event_types"`
		Channel         string      `json:"channel"`
		Receivers       *gjson.Json `json:"receivers"`
		BotIds          *gjson.Json `json:"bot_ids"`
		BotUserIds      *gjson.Json `json:"bot_user_ids"`
		CooldownSeconds int         `json:"cooldown_seconds"`
		Status          string      `json:"status"`
		CreatedBy       int64       `json:"created_by"`
		UpdatedBy       int64       `json:"updated_by"`
		CreatedAt       *gtime.Time `json:"created_at"`
		UpdatedAt       *gtime.Time `json:"updated_at"`
	}
	err = model.Fields("r.id,r.name,r.job_id,COALESCE(j.name,'') AS job_name,r.event_types,r.channel,r.receivers,r.bot_ids,r.bot_user_ids,r.cooldown_seconds,r.status,r.created_by,r.updated_by,r.created_at,r.updated_at").
		Order("r.created_at DESC,r.id DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows)
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.AlertRuleItem, 0, len(rows))
	canManageReceivers, err := systemaccess.HasAnyAccessCode(ctx, userIdFromContext(ctx), []string{"job-center:alert:manage"})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		item := jobmodel.AlertRuleItem{
			AuditInfo: coreModel.AuditInfo{CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt},
			Id:        row.Id, Name: row.Name, JobId: row.JobId, JobName: row.JobName, Channel: row.Channel,
			CooldownSeconds: row.CooldownSeconds, Status: row.Status,
			AlertRuleBots: jobmodel.AlertRuleBots{BotIds: alertbot.ParseIDs(row.BotIds), BotUserIds: alertbot.ParseIDs(row.BotUserIds)},
		}
		if row.EventTypes != nil {
			_ = row.EventTypes.Scan(&item.EventTypes)
		}
		if row.Receivers != nil {
			storedReceivers := jsonStringArray(row.Receivers)
			item.Receivers = make([]string, 0, len(storedReceivers))
			for _, stored := range storedReceivers {
				receiver, decryptErr := envelope.DecryptText(ctx, tenantId, row.Id, PurposeAlertRuleReceiver, stored)
				if decryptErr != nil {
					return nil, decryptErr
				}
				if item.Channel == alertChannelWebhook {
					if receiver, err = maskWebhookReceiver(ctx, tenantId, row.Id, receiver); err != nil {
						return nil, err
					}
				} else if !canManageReceivers {
					receiver = maskAlertReceiver(item.Channel, receiver)
				}
				item.Receivers = append(item.Receivers, receiver)
			}
		}
		items = append(items, item)
	}
	if err := audituser.Fill(ctx, tenantId, items, func(item *jobmodel.AlertRuleItem) *coreModel.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &jobmodel.AlertRuleListOutput{Items: items, Total: total}, nil
}

func maskAlertReceiver(channel, receiver string) string {
	receiver = strings.TrimSpace(receiver)
	if channel == alertChannelEmail {
		parts := strings.Split(receiver, "@")
		if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
			return string([]rune(parts[0])[0]) + "***@" + parts[1]
		}
	}
	if channel == alertChannelWebhook {
		if parsed, err := url.Parse(receiver); err == nil && parsed.Scheme == "https" && parsed.Host != "" {
			return parsed.Scheme + "://" + parsed.Host + "/***"
		}
	}
	return "***"
}

func ensureAlertRuleAccess(ctx context.Context, id int64) (*entity.JobAlertRule, error) {
	model := dao.JobAlertRule.Ctx(ctx).As("r").LeftJoin("job_definition j", "j.id=r.job_id AND j.tenant_id=r.tenant_id").
		Where("r.tenant_id", tenantIdFromContext(ctx)).Where("r.id", id).Where("r.deleted_at IS NULL")
	var err error
	model, err = applyJobDataScope(ctx, model, "j")
	if err != nil {
		return nil, err
	}
	var row entity.JobAlertRule
	if err = optionalScanError(model.Fields("r.*").Scan(&row)); err != nil {
		return nil, err
	}
	if row.Id == 0 {
		return nil, permissionError("job.alert_rule_not_found_or_forbidden")
	}
	return &row, nil
}

// alertRuleReceiversTx 解密规则的接收人并去掉与渠道不符的项。邮件渠道再按生成事件时本租户启用用户的邮箱过滤：
// 保存规则后用户被停用或改了邮箱，旧地址不再收到告警。跳过的接收人只记录指纹，不把邮箱写进日志。
func alertRuleReceiversTx(ctx context.Context, tx gdb.TX, tenantID string, rule entity.JobAlertRule, executionID int64) ([]string, error) {
	receivers := make([]string, 0)
	for _, stored := range jsonStringArray(rule.Receivers) {
		receiver, err := envelope.DecryptText(ctx, tenantID, rule.Id, PurposeAlertRuleReceiver, stored)
		if err != nil {
			return nil, err
		}
		if alertReceiverMatchesChannel(rule.Channel, receiver) {
			receivers = append(receivers, receiver)
		}
	}
	if rule.Channel != alertChannelEmail || len(receivers) == 0 {
		return receivers, nil
	}
	enabled, err := alertmail.EnabledTenantUserEmailsTx(ctx, tx, tenantID, receivers)
	if err != nil {
		return nil, err
	}
	deliverable := make([]string, 0, len(receivers))
	for _, receiver := range receivers {
		if _, ok := enabled[alertmail.Normalize(receiver)]; ok {
			deliverable = append(deliverable, receiver)
			continue
		}
		fingerprint, err := AlertReceiverFingerprint(ctx, tenantID, rule.Id, rule.Channel, receiver)
		if err != nil {
			return nil, err
		}
		g.Log().Warningf(ctx, "任务中心告警邮件接收人已不是本租户启用用户的邮箱，已跳过 tenant=%s rule=%d execution=%d receiver=%s",
			tenantID, rule.Id, executionID, fingerprint)
	}
	return deliverable, nil
}

func requireAllDataScope(ctx context.Context) error {
	scope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil {
		return err
	}
	if scope.Scope != 1 {
		return permissionError("job.all_data_scope_required")
	}
	return nil
}

// ensureAlertRuleWritableTx 是保存告警规则和回收站恢复告警规则共用的检查：关联任务时任务必须在操作人的数据范围内
// （加行锁，防止并发删除）；全局规则（job_id=0）只允许全部数据范围的用户；adding 表示这次写入会多出一条有效规则
// （新建或恢复），此时还要求租户的规则数未达 maxTenantAlertRules。
func ensureAlertRuleWritableTx(ctx context.Context, tx gdb.TX, tenantID string, jobID int64, adding bool) error {
	if jobID > 0 {
		query, err := applyJobDataScope(ctx, dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: tenantID, Id: jobID}), "")
		if err != nil {
			return err
		}
		row, err := query.Fields("id").LockUpdate().One()
		if err != nil {
			return err
		}
		if row.IsEmpty() {
			return permissionError("job.job_unavailable_or_forbidden")
		}
	} else if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	if !adding {
		return nil
	}
	return ensureTenantAlertRuleCapacityTx(ctx, tx, tenantID)
}

// setJobRuleBotsTx 校验规则选的告警机器人和私信人员；渠道不是机器人时清空。
func setJobRuleBotsTx(ctx context.Context, tx gdb.TX, tenantID, channel string, bots jobmodel.AlertRuleBots, data *do.JobAlertRule) (alertbot.Selection, error) {
	var selection alertbot.Selection
	if channel == alertChannelBot {
		var err error
		if selection, err = alertbot.ValidateSelectionTx(ctx, tx, tenantID, alertbot.Selection{BotIDs: bots.BotIds, UserIDs: bots.BotUserIds}); err != nil {
			return selection, err
		}
	}
	data.BotIds, data.BotUserIds = alertbot.IDsJSON(selection.BotIDs), alertbot.IDsJSON(selection.UserIDs)
	return selection, nil
}

// alertTarget 是一条告警要发给的一个接收人。Name 只有机器人渠道有，写进事件给人看。
type alertTarget struct{ Receiver, Name string }

// alertRuleTargetsTx 返回规则触发时要发给的接收人；机器人渠道展开成每个群和每个私信人员各一个。
func alertRuleTargetsTx(ctx context.Context, tx gdb.TX, tenantID string, rule entity.JobAlertRule, executionID int64) ([]alertTarget, error) {
	if rule.Channel == alertChannelBot {
		planned, err := alertbot.PlanTx(ctx, tx, tenantID, alertbot.Selection{BotIDs: alertbot.ParseIDs(rule.BotIds), UserIDs: alertbot.ParseIDs(rule.BotUserIds)})
		if err != nil {
			return nil, err
		}
		targets := make([]alertTarget, 0, len(planned))
		for _, target := range planned {
			targets = append(targets, alertTarget(target))
		}
		return targets, nil
	}
	receivers, err := alertRuleReceiversTx(ctx, tx, tenantID, rule, executionID)
	targets := make([]alertTarget, 0, len(receivers))
	for _, receiver := range receivers {
		targets = append(targets, alertTarget{Receiver: receiver})
	}
	return targets, err
}

func (s *Service) AlertRuleCreate(ctx context.Context, input jobmodel.AlertRuleCreateInput) (int64, error) {
	if strings.TrimSpace(input.Name) == "" || len(input.EventTypes) == 0 || strings.TrimSpace(input.Channel) == "" || (len(input.Receivers) == 0 && input.Channel != alertChannelBot) {
		return 0, inputError("job.alert_rule_incomplete")
	}
	if input.CooldownSeconds < minAlertCooldownSeconds {
		return 0, inputError("job.alert_cooldown_too_short")
	}
	eventTypes, err := normalizeAlertEventTypes(input.EventTypes)
	if err != nil {
		return 0, err
	}

	channel, receivers, err := normalizeAlertTargets(input.Channel, input.Receivers)
	if err != nil {
		return 0, err
	}
	if err = validateAlertTargetsNetwork(ctx, channel, receivers, net.DefaultResolver); err != nil {
		return 0, err
	}
	tenantId, userId := tenantIdFromContext(ctx), userIdFromContext(ctx)
	if input.JobId > 0 {
		if _, err = ensureJobAccess(ctx, tenantId, input.JobId); err != nil {
			return 0, err
		}
	} else if err = requireAllDataScope(ctx); err != nil {
		return 0, err
	}

	recordID := snowflake.GenID()

	encryptedReceivers := make([]string, 0, len(receivers))
	for _, receiver := range receivers {
		encrypted, encryptErr := envelope.EncryptText(ctx, tenantId, recordID, PurposeAlertRuleReceiver, receiver)
		if encryptErr != nil {
			return 0, encryptErr
		}
		encryptedReceivers = append(encryptedReceivers, encrypted)
	}
	data := do.JobAlertRule{TenantId: tenantId, JobId: input.JobId, Name: strings.TrimSpace(input.Name), EventTypes: gjson.New(eventTypes), Channel: channel, Receivers: gjson.New(encryptedReceivers), CooldownSeconds: input.CooldownSeconds, Status: normalizeStatus(input.Enabled), UpdatedBy: userId}
	return recordID, s.transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if channel == alertChannelInbox {
			ids := gconv.Int64s(receivers)
			rows, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantId, Status: 1}).WhereIn("id", ids).Fields("id").Order("id").LockUpdate().Array()
			if err != nil {
				return err
			}
			if len(rows) != len(ids) {
				return inputError("job.alert_receiver_user_unavailable")
			}
		}
		if channel == alertChannelEmail {
			if err := alertmail.EnsureTenantUserEmailsTx(ctx, tx, tenantId, receivers); err != nil {
				return err
			}
		}
		if _, err := setJobRuleBotsTx(ctx, tx, tenantId, channel, input.AlertRuleBots, &data); err != nil {
			return err
		}
		if err := ensureAlertRuleWritableTx(ctx, tx, tenantId, input.JobId, true); err != nil {
			return err
		}

		data.Id, data.CreatedBy = recordID, userId
		_, err := dao.JobAlertRule.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
}

func (s *Service) AlertRuleUpdate(ctx context.Context, input jobmodel.AlertRuleUpdateInput) (int64, error) {
	if input.Id <= 0 {
		return 0, inputerror.Invalid("common.id_required")
	}
	if strings.TrimSpace(input.Name) == "" || len(input.EventTypes) == 0 || strings.TrimSpace(input.Channel) == "" || (len(input.Receivers) == 0 && input.Channel != alertChannelBot) {
		return 0, inputError("job.alert_rule_incomplete")
	}
	if input.CooldownSeconds < minAlertCooldownSeconds {
		return 0, inputError("job.alert_cooldown_too_short")
	}
	eventTypes, err := normalizeAlertEventTypes(input.EventTypes)
	if err != nil {
		return 0, err
	}

	existing, accessErr := ensureAlertRuleAccess(ctx, input.Id)
	if accessErr != nil {
		return 0, accessErr
	}
	if input.Receivers, err = restoreMaskedWebhookReceivers(ctx, *existing, input.Channel, input.Receivers); err != nil {
		return 0, err
	}

	channel, receivers, err := normalizeAlertTargets(input.Channel, input.Receivers)
	if err != nil {
		return 0, err
	}
	if err = validateAlertTargetsNetwork(ctx, channel, receivers, net.DefaultResolver); err != nil {
		return 0, err
	}
	tenantId, userId := tenantIdFromContext(ctx), userIdFromContext(ctx)
	if input.JobId > 0 {
		if _, err = ensureJobAccess(ctx, tenantId, input.JobId); err != nil {
			return 0, err
		}
	} else if err = requireAllDataScope(ctx); err != nil {
		return 0, err
	}

	if _, err = ensureAlertRuleAccess(ctx, input.Id); err != nil {
		return 0, err
	}

	encryptedReceivers := make([]string, 0, len(receivers))
	for _, receiver := range receivers {
		encrypted, encryptErr := envelope.EncryptText(ctx, tenantId, input.Id, PurposeAlertRuleReceiver, receiver)
		if encryptErr != nil {
			return 0, encryptErr
		}
		encryptedReceivers = append(encryptedReceivers, encrypted)
	}
	data := do.JobAlertRule{TenantId: tenantId, JobId: input.JobId, Name: strings.TrimSpace(input.Name), EventTypes: gjson.New(eventTypes), Channel: channel, Receivers: gjson.New(encryptedReceivers), CooldownSeconds: input.CooldownSeconds, Status: normalizeStatus(input.Enabled), UpdatedBy: userId}
	return input.Id, s.transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if channel == alertChannelInbox {
			ids := gconv.Int64s(receivers)
			rows, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantId, Status: 1}).WhereIn("id", ids).Fields("id").Order("id").LockUpdate().Array()
			if err != nil {
				return err
			}
			if len(rows) != len(ids) {
				return inputError("job.alert_receiver_user_unavailable")
			}
		}
		if channel == alertChannelEmail {
			if err := alertmail.EnsureTenantUserEmailsTx(ctx, tx, tenantId, receivers); err != nil {
				return err
			}
		}
		selection, err := setJobRuleBotsTx(ctx, tx, tenantId, channel, input.AlertRuleBots, &data)
		if err != nil {
			return err
		}
		if err := ensureAlertRuleWritableTx(ctx, tx, tenantId, input.JobId, false); err != nil {
			return err
		}

		if _, err := ensureAlertRuleAccess(ctx, input.Id); err != nil {
			return err
		}
		result, err := dao.JobAlertRule.Ctx(ctx).TX(tx).Where(do.JobAlertRule{Id: input.Id, TenantId: tenantId}).Data(data).Update()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return businessError("job.alert_rule_not_found")
		}
		if !input.Enabled {
			return cancelAlertRuleEventsTx(ctx, tx, tenantId, []int64{input.Id}, nil, alertReasonRuleDisabled)
		}
		if channel == alertChannelBot {
			planned, err := alertbot.PlanTx(ctx, tx, tenantId, selection)
			if err != nil {
				return err
			}
			for _, target := range planned {
				receivers = append(receivers, target.Receiver)
			}
		}
		keep := &alertEventTargets{Channel: channel, Fingerprints: make([]string, 0, len(receivers))}
		for _, receiver := range receivers {
			fingerprint, err := AlertReceiverFingerprint(ctx, tenantId, input.Id, channel, receiver)
			if err != nil {
				return err
			}
			keep.Fingerprints = append(keep.Fingerprints, fingerprint)
		}
		return cancelAlertRuleEventsTx(ctx, tx, tenantId, []int64{input.Id}, keep, alertReasonReceiverRemoved)
	})
}

func (s *Service) AlertRuleDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err = ensureAlertRuleAccess(ctx, id); err != nil {
			return err
		}
	}
	tenantID, userID := tenantIdFromContext(ctx), userIdFromContext(ctx)
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			row, err := tx.Model(dao.JobAlertRule.Table()).Ctx(txCtx).Where(do.JobAlertRule{Id: id, TenantId: tenantID}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				return businessError("job.alert_rule_not_found")
			}
			// 告警事件是历史引用，不拦；排队中的事件在下面取消。
			if err = relations.ValidateDeletedDataReferences(txCtx, tx, "job_alert_rule", id, true); err != nil {
				return err
			}
			model := tx.Model(dao.JobAlertRule.Table()).Ctx(txCtx).Where(do.JobAlertRule{Id: id, TenantId: tenantID})
			if _, err = model.Data(do.JobAlertRule{
				Status: jobmodel.StatusDisabled, DeletedBy: userID, UpdatedBy: userID,
			}).Update(); err != nil {
				return err
			}
			if _, err = model.Delete(); err != nil {
				return err
			}
			if err = cancelAlertRuleEventsTx(txCtx, tx, tenantID, []int64{id}, nil, alertReasonRuleDeleted); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) AlertRuleStatus(ctx context.Context, ids []int64, enabled bool) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err = ensureAlertRuleAccess(ctx, id); err != nil {
			return err
		}
	}
	tenantID := tenantIdFromContext(ctx)
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		result, err := dao.JobAlertRule.Ctx(txCtx).TX(tx).Where(do.JobAlertRule{TenantId: tenantID}).WhereIn("id", ids).
			Data(do.JobAlertRule{Status: normalizeStatus(enabled), UpdatedBy: userIdFromContext(ctx)}).Update()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected != int64(len(ids)) {
			return businessError("job.alert_rules_partially_missing")
		}
		if enabled {
			return nil
		}
		return cancelAlertRuleEventsTx(txCtx, tx, tenantID, ids, nil, alertReasonRuleDisabled)
	})
}

// alertEventTargets 是规则当前的渠道和接收人指纹。
type alertEventTargets struct {
	Channel      string
	Fingerprints []string
}

// cancelAlertRuleEventsTx 取消规则排队中和等待重试的事件：规则删除、停用后，或接收人被移出规则后，旧事件不再对外发送
// （与系统监控的 cancelMonitorRuleDeliveriesTx 一致）。keep 不为空时只取消渠道不同或接收人已不在规则里的事件。
// 正在发送的事件不动。reason 是取消原因的编码（alertReason*）。
func cancelAlertRuleEventsTx(ctx context.Context, tx gdb.TX, tenantID string, ruleIDs []int64, keep *alertEventTargets, reason string) error {
	model := tx.Model(dao.JobAlertEvent.Table()).Ctx(ctx).Where(do.JobAlertEvent{TenantId: tenantID}).
		WhereIn("rule_id", ruleIDs).WhereIn("status", []string{alertStatusQueued, alertStatusFailed})
	if keep != nil {
		model = model.Where("(channel<>? OR COALESCE(payload->>'receiverFingerprint','') NOT IN(?))", keep.Channel, keep.Fingerprints)
	}
	_, err := model.Data(do.JobAlertEvent{Status: alertStatusCancelled, ErrorMessage: reason, TextParams: i18n.ParamsJSON(nil)}).Update()
	return err
}

// maskWebhookReceiver 只保留协议和主机，再附上接收人指纹的前 8 位：路径和查询串里常有机器人令牌，对任何人都不回显；
// 指纹让同一主机下的多个地址可以区分，编辑时原样提交掩码即保留原地址（见 restoreMaskedWebhookReceivers）。
func maskWebhookReceiver(ctx context.Context, tenantID string, ruleID int64, receiver string) (string, error) {
	fingerprint, err := AlertReceiverFingerprint(ctx, tenantID, ruleID, alertChannelWebhook, receiver)
	if err != nil {
		return "", err
	}
	if len(fingerprint) > 8 {
		fingerprint = fingerprint[:8]
	}
	return maskAlertReceiver(alertChannelWebhook, receiver) + "#" + fingerprint, nil
}

// restoreMaskedWebhookReceivers 把编辑时原样提交的掩码换回规则里保存的 Webhook 地址；其他接收人原样返回，
// 由保存时的格式和网络校验处理（掩码带片段，换不回来时会被拒绝）。
func restoreMaskedWebhookReceivers(ctx context.Context, rule entity.JobAlertRule, channel string, submitted []string) ([]string, error) {
	if strings.TrimSpace(channel) != alertChannelWebhook || rule.Channel != alertChannelWebhook {
		return submitted, nil
	}
	stored := make(map[string]string)
	for _, ciphertext := range jsonStringArray(rule.Receivers) {
		receiver, err := envelope.DecryptText(ctx, rule.TenantId, rule.Id, PurposeAlertRuleReceiver, ciphertext)
		if err != nil {
			return nil, err
		}
		masked, err := maskWebhookReceiver(ctx, rule.TenantId, rule.Id, receiver)
		if err != nil {
			return nil, err
		}
		stored[masked] = receiver
	}
	restored := make([]string, 0, len(submitted))
	for _, receiver := range submitted {
		if original, ok := stored[strings.TrimSpace(receiver)]; ok {
			receiver = original
		}
		restored = append(restored, receiver)
	}
	return restored, nil
}

// alertRuleTargets 返回规则当前的渠道和全部接收人指纹。
func alertRuleTargets(ctx context.Context, rule entity.JobAlertRule) (alertEventTargets, error) {
	targets := alertEventTargets{Channel: rule.Channel}
	for _, ciphertext := range jsonStringArray(rule.Receivers) {
		receiver, err := envelope.DecryptText(ctx, rule.TenantId, rule.Id, PurposeAlertRuleReceiver, ciphertext)
		if err != nil {
			return targets, err
		}
		fingerprint, err := AlertReceiverFingerprint(ctx, rule.TenantId, rule.Id, rule.Channel, receiver)
		if err != nil {
			return targets, err
		}
		targets.Fingerprints = append(targets.Fingerprints, fingerprint)
	}
	return targets, nil
}
