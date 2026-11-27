package jobcenter

import (
	"context"
	"net"
	"net/url"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/fieldpolicy"
	coreModel "vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	"vogo/internal/service/audituser"
	systemservice "vogo/internal/service/system"
	"vogo/internal/utility/batchids"
	"vogo/utility"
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
		model = model.Where(fieldpolicy.KeywordSQL(ctx, "r.name ILIKE ?"), "%"+keyword+"%")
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
		CooldownSeconds int         `json:"cooldown_seconds"`
		Status          string      `json:"status"`
		CreatedBy       int64       `json:"created_by"`
		UpdatedBy       int64       `json:"updated_by"`
		CreatedAt       string      `json:"created_at"`
		UpdatedAt       string      `json:"updated_at"`
	}
	err = model.Fields("r.id,r.name,r.job_id,COALESCE(j.name,'') AS job_name,r.event_types,r.channel,r.receivers,r.cooldown_seconds,r.status,r.created_by,r.updated_by,r.created_at,r.updated_at").
		Order("r.created_at DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows)
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.AlertRuleItem, 0, len(rows))
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return nil, err
	}
	canManageReceivers, err := systemservice.Menu().HasAnyAccessCode(ctx, userIdFromContext(ctx), []string{"job-center:alert:manage"})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		item := jobmodel.AlertRuleItem{
			AuditInfo: coreModel.AuditInfo{CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt},
			Id:        row.Id, Name: row.Name, JobId: row.JobId, JobName: row.JobName, Channel: row.Channel,
			CooldownSeconds: row.CooldownSeconds, Status: row.Status,
		}
		if row.EventTypes != nil {
			_ = row.EventTypes.Scan(&item.EventTypes)
		}
		if row.Receivers != nil {
			storedReceivers := jsonStringArray(row.Receivers)
			item.Receivers = make([]string, 0, len(storedReceivers))
			for _, stored := range storedReceivers {
				receiver, _, decryptErr := jobpayload.DecryptText(key, tenantId, row.Id, jobpayload.PurposeAlertRuleReceiver, stored)
				if decryptErr != nil {
					return nil, decryptErr
				}
				if !canManageReceivers {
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
		return nil, permissionError("告警规则不存在或无权访问")
	}
	return &row, nil
}

func normalizeAlertEmail(receiver string) string {
	return strings.ToLower(strings.TrimSpace(receiver))
}

// enabledTenantUserEmailsTx 返回 receivers 中属于本租户启用用户的邮箱集合（按 normalizeAlertEmail 归一化）。
func enabledTenantUserEmailsTx(ctx context.Context, tx gdb.TX, tenantId string, receivers []string) (map[string]struct{}, error) {
	emails := make([]string, 0, len(receivers))
	for _, receiver := range receivers {
		emails = append(emails, normalizeAlertEmail(receiver))
	}
	enabled := make(map[string]struct{}, len(emails))
	if len(emails) == 0 {
		return enabled, nil
	}
	matched, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantId, Status: 1}).
		Where("LOWER(email) IN(?)", emails).Fields("DISTINCT LOWER(email) AS email").Array()
	if err != nil {
		return nil, err
	}
	for _, email := range matched {
		enabled[email.String()] = struct{}{}
	}
	return enabled, nil
}

// ensureAlertEmailsBelongToTenantUsersTx 要求邮件接收人都是本租户启用用户的邮箱。告警邮件经平台发件账户发出，
// 不能被当作向任意外部地址群发的通道。生成告警事件和领取投递时还会按当时的用户状态再过滤，
// 见 createAlertEvents 与 screenClaimedAlertEmailsTx。
func ensureAlertEmailsBelongToTenantUsersTx(ctx context.Context, tx gdb.TX, tenantId string, receivers []string) error {
	enabled, err := enabledTenantUserEmailsTx(ctx, tx, tenantId, receivers)
	if err != nil {
		return err
	}
	for _, receiver := range receivers {
		if _, ok := enabled[normalizeAlertEmail(receiver)]; !ok {
			return inputError("邮件接收人必须是本租户启用用户的邮箱")
		}
	}
	return nil
}

// alertRuleReceiversTx 解密规则的接收人并去掉与渠道不符的项。邮件渠道再按生成事件时本租户启用用户的邮箱过滤：
// 保存规则后用户被停用或改了邮箱，旧地址不再收到告警。跳过的接收人只记录指纹，不把邮箱写进日志。
func alertRuleReceiversTx(ctx context.Context, tx gdb.TX, key []byte, tenantID string, rule entity.JobAlertRule, executionID int64) ([]string, error) {
	receivers := make([]string, 0)
	for _, stored := range jsonStringArray(rule.Receivers) {
		receiver, _, err := jobpayload.DecryptText(key, tenantID, rule.Id, jobpayload.PurposeAlertRuleReceiver, stored)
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
	enabled, err := enabledTenantUserEmailsTx(ctx, tx, tenantID, receivers)
	if err != nil {
		return nil, err
	}
	deliverable := make([]string, 0, len(receivers))
	for _, receiver := range receivers {
		if _, ok := enabled[normalizeAlertEmail(receiver)]; ok {
			deliverable = append(deliverable, receiver)
			continue
		}
		g.Log().Warningf(ctx, "任务中心告警邮件接收人已不是本租户启用用户的邮箱，已跳过 tenant=%s rule=%d execution=%d receiver=%s",
			tenantID, rule.Id, executionID, alertReceiverFingerprint(key, tenantID, rule.Id, rule.Channel, receiver))
	}
	return deliverable, nil
}

func requireAllDataScope(ctx context.Context) error {
	scope, err := systemservice.Role().CurrentDataScope(ctx)
	if err != nil {
		return err
	}
	if scope.Scope != 1 {
		return permissionError("该操作仅允许全数据范围用户执行")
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
			return permissionError("任务不存在、已删除或无权访问")
		}
	} else if err := requireAllDataScope(ctx); err != nil {
		return err
	}
	if !adding {
		return nil
	}
	return ensureTenantAlertRuleCapacityTx(ctx, tx, tenantID)
}

func (s *Service) AlertRuleSave(ctx context.Context, input jobmodel.AlertRuleSaveInput) (int64, error) {
	if strings.TrimSpace(input.Name) == "" || len(input.EventTypes) == 0 || strings.TrimSpace(input.Channel) == "" || len(input.Receivers) == 0 {
		return 0, inputError("告警规则参数不完整")
	}
	if input.CooldownSeconds < minAlertCooldownSeconds {
		return 0, inputErrorf("告警静默时间不能小于 %d 秒", minAlertCooldownSeconds)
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
	creating := input.Id == 0
	if !creating {
		if _, err = ensureAlertRuleAccess(ctx, input.Id); err != nil {
			return 0, err
		}
	}
	if creating {
		input.Id = utility.GenID()
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return 0, err
	}
	encryptedReceivers := make([]string, 0, len(receivers))
	for _, receiver := range receivers {
		encrypted, encryptErr := jobpayload.EncryptText(key, tenantId, input.Id, jobpayload.PurposeAlertRuleReceiver, receiver)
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
				return inputError("接收用户不存在或已停用")
			}
		}
		if channel == alertChannelEmail {
			if err := ensureAlertEmailsBelongToTenantUsersTx(ctx, tx, tenantId, receivers); err != nil {
				return err
			}
		}
		if err := ensureAlertRuleWritableTx(ctx, tx, tenantId, input.JobId, creating); err != nil {
			return err
		}
		if !creating {
			if _, err := ensureAlertRuleAccess(ctx, input.Id); err != nil {
				return err
			}
			result, err := dao.JobAlertRule.Ctx(ctx).TX(tx).Where(do.JobAlertRule{Id: input.Id, TenantId: tenantId}).Data(data).Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected == 0 {
				return businessError("告警规则不存在")
			}
			return nil
		}
		data.Id, data.CreatedBy = input.Id, userId
		_, err := dao.JobAlertRule.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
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
			model := tx.Model(dao.JobAlertRule.Table()).Ctx(txCtx).Where(do.JobAlertRule{Id: id, TenantId: tenantID})
			result, err := model.Data(do.JobAlertRule{
				Status: jobmodel.StatusDisabled, DeletedBy: userID, UpdatedBy: userID,
			}).Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected == 0 {
				return businessError("告警规则不存在")
			}
			if _, err = model.Delete(); err != nil {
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
	result, err := dao.JobAlertRule.Ctx(ctx).Where(do.JobAlertRule{TenantId: tenantIdFromContext(ctx)}).WhereIn("id", ids).
		Data(do.JobAlertRule{Status: normalizeStatus(enabled), UpdatedBy: userIdFromContext(ctx)}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != int64(len(ids)) {
		return businessError("部分告警规则不存在")
	}
	return nil
}
