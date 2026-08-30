package jobcenter

import (
	"context"
	"net"
	"net/url"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/security/jobpayload"
	coreService "vogo/internal/service"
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
		model = model.Where("r.name ILIKE ?", "%"+keyword+"%")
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
		Channels        *gjson.Json `json:"channels"`
		Receivers       *gjson.Json `json:"receivers"`
		CooldownSeconds int         `json:"cooldown_seconds"`
		Status          string      `json:"status"`
		UpdatedAt       string      `json:"updated_at"`
	}
	err = model.Fields("r.id,r.name,r.job_id,COALESCE(j.name,'') AS job_name,r.event_types,r.channels,r.receivers,r.cooldown_seconds,r.status,r.updated_at").
		Order("r.created_at DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows)
	if err != nil {
		return nil, err
	}
	items := make([]jobmodel.AlertRuleItem, 0, len(rows))
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return nil, err
	}
	canManageReceivers, err := coreService.Menu().HasAnyAccessCode(ctx, userIdFromContext(ctx), []string{"job-center:alert:manage"})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		item := jobmodel.AlertRuleItem{Id: row.Id, Name: row.Name, JobId: row.JobId, JobName: row.JobName, CooldownSeconds: row.CooldownSeconds, Status: row.Status, UpdatedAt: row.UpdatedAt}
		if row.EventTypes != nil {
			_ = row.EventTypes.Scan(&item.EventTypes)
		}
		if row.Channels != nil {
			_ = row.Channels.Scan(&item.Channels)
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
					receiver = maskAlertReceiver(item.Channels, receiver)
				}
				item.Receivers = append(item.Receivers, receiver)
			}
		}
		items = append(items, item)
	}
	return &jobmodel.AlertRuleListOutput{Items: items, Total: total}, nil
}

func maskAlertReceiver(channels []string, receiver string) string {
	receiver = strings.TrimSpace(receiver)
	if len(channels) == 1 && channels[0] == alertChannelEmail {
		parts := strings.Split(receiver, "@")
		if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
			return string([]rune(parts[0])[0]) + "***@" + parts[1]
		}
	}
	if len(channels) == 1 && channels[0] == alertChannelWebhook {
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

func requireAllDataScope(ctx context.Context) error {
	scope, err := coreService.Role().CurrentDataScope(ctx)
	if err != nil {
		return err
	}
	if scope.Scope != 1 {
		return permissionError("该操作仅允许全数据范围用户执行")
	}
	return nil
}

func (s *Service) AlertRuleSave(ctx context.Context, input jobmodel.AlertRuleSaveInput) (int64, error) {
	if strings.TrimSpace(input.Name) == "" || len(input.EventTypes) == 0 || len(input.Channels) == 0 || len(input.Receivers) == 0 || input.CooldownSeconds < 0 {
		return 0, inputError("告警规则参数不完整")
	}
	eventTypes, err := normalizeAlertEventTypes(input.EventTypes)
	if err != nil {
		return 0, err
	}
	channels, receivers, err := normalizeAlertTargets(input.Channels, input.Receivers)
	if err != nil {
		return 0, err
	}
	if err = validateAlertTargetsNetwork(ctx, channels, receivers, net.DefaultResolver); err != nil {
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
	data := do.JobAlertRule{TenantId: tenantId, JobId: input.JobId, Name: strings.TrimSpace(input.Name), EventTypes: gjson.New(eventTypes), Channels: gjson.New(channels), Receivers: gjson.New(encryptedReceivers), CooldownSeconds: input.CooldownSeconds, Status: normalizeStatus(input.Enabled), UpdatedBy: userId}
	if !creating {
		result, err := dao.JobAlertRule.Ctx(ctx).Where(do.JobAlertRule{Id: input.Id, TenantId: tenantId}).Data(data).Update()
		if err != nil {
			return 0, err
		}
		if affected, _ := result.RowsAffected(); affected == 0 {
			return 0, businessError("告警规则不存在")
		}
		return input.Id, nil
	}
	data.Id, data.CreatedBy = input.Id, userId
	_, err = dao.JobAlertRule.Ctx(ctx).Data(data).Insert()
	return input.Id, err
}

func (s *Service) AlertRuleDelete(ctx context.Context, id int64) error {
	if _, err := ensureAlertRuleAccess(ctx, id); err != nil {
		return err
	}
	tenantID, userID := tenantIdFromContext(ctx), userIdFromContext(ctx)
	return s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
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
		_, err = model.Delete()
		return err
	})
}

func (s *Service) AlertRuleStatus(ctx context.Context, id int64, enabled bool) error {
	if _, err := ensureAlertRuleAccess(ctx, id); err != nil {
		return err
	}
	result, err := dao.JobAlertRule.Ctx(ctx).Where(do.JobAlertRule{Id: id, TenantId: tenantIdFromContext(ctx)}).Data(do.JobAlertRule{Status: normalizeStatus(enabled), UpdatedBy: userIdFromContext(ctx)}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return businessError("告警规则不存在")
	}
	return nil
}
