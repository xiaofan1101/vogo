package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"vogo/internal/fieldpolicy"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/listfilter"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/jobpayload"
	"vogo/internal/security/outboundhttp"
	"vogo/internal/security/safelog"
	"vogo/internal/service/audituser"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

const (
	smsProviderMock       = "mock"
	smsProviderHTTP       = "http"
	smsResponseMaxSize    = 64 * 1024
	smsSendingRecoveryAge = 15 * time.Minute
)

var (
	smsCodePattern        = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)
	smsRequestIDPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
	smsTemplateTokenRegex = regexp.MustCompile(`\{\{\s*([a-z][a-z0-9_.-]{0,63})\s*\}\}`)
)

type sSMS struct{}

var smsService = &sSMS{}

func SMS() *sSMS {
	return smsService
}

func smsInputError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

func validateSmsRequestID(requestID string) error {
	if !smsRequestIDPattern.MatchString(requestID) {
		return smsInputError("短信发送幂等键格式无效")
	}
	return nil
}

func requireSingleSmsLogRow(result sql.Result, message string) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return smsInputError(message)
	}
	return nil
}

func (s *sSMS) TemplateList(ctx context.Context, input *model.SmsTemplateListInput) (*model.SmsTemplateListOutput, error) {
	createdRange, err := parseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantID := tenantIdFromContext(ctx)
	output := &model.SmsTemplateListOutput{Items: []model.SmsTemplateItem{}}
	err = Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		query := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenantID})
		if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "name ILIKE ? OR code ILIKE ?"), "%"+keyword+"%", "%"+keyword+"%")
		}
		if input.Status > 0 {
			query = query.Where(do.SmsTemplate{Status: input.Status})
		}
		query = createdRange.apply(query, "created_at")
		if input.Signature != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "signature ILIKE ?"), "%"+strings.TrimSpace(input.Signature)+"%")
		}
		if input.ProviderTemplateId != "" {
			query = query.Where("provider_template_id", strings.TrimSpace(input.ProviderTemplateId))
		}
		filters, err := listfilter.Prepare(ctx, tx, tenantID, "smsTemplate", input.Filters, nil)
		if err != nil {
			return err
		}
		query = filters.Apply(query)
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		if err := query.Fields("id,code,name,content,provider_template_id,signature,status,remark,created_by,updated_by,created_at,updated_at").
			Order("created_at DESC,id DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&output.Items); err != nil {
			return err
		}
		return audituser.FillTx(ctx, tx, tenantID, output.Items, func(item *model.SmsTemplateItem) *model.AuditInfo {
			return &item.AuditInfo
		})
	})
	return output, err
}

func (s *sSMS) TemplateSave(ctx context.Context, input *model.SmsTemplateSaveInput) (int64, error) {
	input.Code = strings.ToLower(strings.TrimSpace(input.Code))
	input.Name = strings.TrimSpace(input.Name)
	input.Content = strings.TrimSpace(input.Content)
	if !smsCodePattern.MatchString(input.Code) || input.Name == "" || input.Content == "" {
		return 0, smsInputError("短信模板编码、名称或内容无效")
	}
	if input.Status != consts.StatusEnabled && input.Status != consts.StatusDisabled {
		return 0, smsInputError("短信模板状态无效")
	}
	tenantID := tenantIdFromContext(ctx)
	templateID := input.Id
	if templateID == 0 {
		templateID = utility.GenID()
	}
	err := Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := validateSmsTemplateVariablesTx(ctx, tx, tenantID, input.Content, false); err != nil {
			return err
		}
		data := do.SmsTemplate{Code: input.Code, Name: input.Name, Content: input.Content,
			ProviderTemplateId: strings.TrimSpace(input.ProviderTemplateId), Signature: strings.TrimSpace(input.Signature),
			Status: input.Status, Remark: input.Remark, UpdatedBy: userIdFromContext(ctx)}
		if input.Id > 0 {
			result, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{Id: input.Id, TenantId: tenantID}).Data(data).Update()
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected == 0 {
				return smsInputError("短信模板不存在")
			}
			return nil
		}
		data.Id, data.TenantId, data.CreatedBy = templateID, tenantID, userIdFromContext(ctx)
		_, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
	return templateID, err
}

func (s *sSMS) TemplateDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := tenantIdFromContext(ctx)
	return Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range uniqueInt64s(ids) {
			if _, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{Id: id, TenantId: tenantID}).
				Data(do.SmsTemplate{DeletedBy: userIdFromContext(ctx)}).Update(); err != nil {
				return err
			}
			if _, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{Id: id, TenantId: tenantID}).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sSMS) TemplateStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return smsInputError("短信模板状态无效")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := tenantIdFromContext(ctx)
	return Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenantID}).WhereIn("id", ids).
			Data(do.SmsTemplate{Status: status, UpdatedBy: userIdFromContext(ctx)}).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected != int64(len(ids)) {
			return smsInputError("部分短信模板不存在")
		}
		return nil
	})
}

func (s *sSMS) VariableList(ctx context.Context, input *model.SmsVariableListInput) (*model.SmsVariableListOutput, error) {
	createdRange, err := parseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantID := tenantIdFromContext(ctx)
	output := &model.SmsVariableListOutput{Items: []model.SmsVariableItem{}}
	err = Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		query := dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{TenantId: tenantID})
		if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "name ILIKE ? OR code ILIKE ?"), "%"+keyword+"%", "%"+keyword+"%")
		}
		if input.Status > 0 {
			query = query.Where(do.SmsVariable{Status: input.Status})
		}
		query = createdRange.apply(query, "created_at")
		if input.Example != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "example ILIKE ?"), "%"+strings.TrimSpace(input.Example)+"%")
		}
		filters, err := listfilter.Prepare(ctx, tx, tenantID, "smsVariable", input.Filters, nil)
		if err != nil {
			return err
		}
		query = filters.Apply(query)
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		if err := query.Fields("id,code,name,example,status,remark,created_by,updated_by,created_at,updated_at").Order("created_at DESC,id DESC").
			Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&output.Items); err != nil {
			return err
		}
		return audituser.FillTx(ctx, tx, tenantID, output.Items, func(item *model.SmsVariableItem) *model.AuditInfo {
			return &item.AuditInfo
		})
	})
	return output, err
}

func (s *sSMS) VariableSave(ctx context.Context, input *model.SmsVariableSaveInput) (int64, error) {
	input.Code = strings.ToLower(strings.TrimSpace(input.Code))
	input.Name = strings.TrimSpace(input.Name)
	if !smsCodePattern.MatchString(input.Code) || input.Name == "" || len(input.Example) > 255 {
		return 0, smsInputError("短信变量编码、名称或示例无效")
	}
	if input.Status != consts.StatusEnabled && input.Status != consts.StatusDisabled {
		return 0, smsInputError("短信变量状态无效")
	}
	tenantID := tenantIdFromContext(ctx)
	variableID := input.Id
	if variableID == 0 {
		variableID = utility.GenID()
	}
	err := Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		data := do.SmsVariable{Code: input.Code, Name: input.Name, Example: input.Example, Status: input.Status,
			Remark: input.Remark, UpdatedBy: userIdFromContext(ctx)}
		if input.Id > 0 {
			var current entity.SmsVariable
			if err := dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{Id: input.Id, TenantId: tenantID}).
				LockUpdate().Scan(&current); err != nil && !isNoRowsError(err) {
				return err
			}
			if current.Id == 0 {
				return smsInputError("短信变量不存在")
			}
			if current.Code != input.Code || (current.Status == consts.StatusEnabled && input.Status == consts.StatusDisabled) {
				referenced, err := smsVariableReferencedTx(ctx, tx, tenantID, current.Code)
				if err != nil {
					return err
				}
				if referenced {
					return smsInputError("短信变量仍被模板引用，不能修改编码或停用")
				}
			}
			result, err := dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{Id: input.Id, TenantId: tenantID}).Data(data).Update()
			if err != nil {
				return err
			}
			affected, _ := result.RowsAffected()
			if affected == 0 {
				return smsInputError("短信变量不存在")
			}
			return nil
		}
		data.Id, data.TenantId, data.CreatedBy = variableID, tenantID, userIdFromContext(ctx)
		_, err := dao.SmsVariable.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
	return variableID, err
}

func (s *sSMS) VariableDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := tenantIdFromContext(ctx)
	return Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range uniqueInt64s(ids) {
			var variable entity.SmsVariable
			if err := dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{Id: id, TenantId: tenantID}).
				LockUpdate().Scan(&variable); err != nil && !isNoRowsError(err) {
				return err
			}
			if variable.Id == 0 {
				continue
			}
			referenced, err := smsVariableReferencedTx(ctx, tx, tenantID, variable.Code)
			if err != nil {
				return err
			}
			if referenced {
				return smsInputError("短信变量仍被模板引用，不能删除")
			}
			if _, err = dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{Id: id, TenantId: tenantID}).
				Data(do.SmsVariable{DeletedBy: userIdFromContext(ctx)}).Update(); err != nil {
				return err
			}
			if _, err = dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{Id: id, TenantId: tenantID}).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sSMS) VariableStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return smsInputError("短信变量状态无效")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := tenantIdFromContext(ctx)
	return Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{TenantId: tenantID}).WhereIn("id", ids).
			Data(do.SmsVariable{Status: status, UpdatedBy: userIdFromContext(ctx)}).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected != int64(len(ids)) {
			return smsInputError("部分短信变量不存在")
		}
		return nil
	})
}

func smsTemplateVariables(content string) []string {
	seen := map[string]struct{}{}
	for _, match := range smsTemplateTokenRegex.FindAllStringSubmatch(content, -1) {
		seen[match[1]] = struct{}{}
	}
	result := make([]string, 0, len(seen))
	for code := range seen {
		result = append(result, code)
	}
	sort.Strings(result)
	return result
}

func validateSmsTemplateVariablesTx(ctx context.Context, tx gdb.TX, tenantID, content string, enabledOnly bool) error {
	codes := smsTemplateVariables(content)
	if len(codes) == 0 {
		return nil
	}
	query := dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{TenantId: tenantID}).WhereIn("code", codes)
	if enabledOnly {
		query = query.Where(do.SmsVariable{Status: consts.StatusEnabled})
	}
	var variables []struct {
		Code string `json:"code"`
	}
	if err := query.Fields("code").Order("code").LockUpdate().Scan(&variables); err != nil {
		return err
	}
	if len(variables) != len(codes) {
		return smsInputError("模板包含未登记或已停用的变量")
	}
	return nil
}

func smsVariableReferencedTx(ctx context.Context, tx gdb.TX, tenantID, code string) (bool, error) {
	var templates []struct {
		Content string `json:"content"`
	}
	if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Fields("content").
		Where(do.SmsTemplate{TenantId: tenantID}).Where("content LIKE ?", "%"+code+"%").Scan(&templates); err != nil {
		return false, err
	}
	for _, template := range templates {
		for _, variable := range smsTemplateVariables(template.Content) {
			if variable == code {
				return true, nil
			}
		}
	}
	return false, nil
}

func renderSmsTemplate(content string, values map[string]string) (string, []string, error) {
	variables := smsTemplateVariables(content)
	allowed := make(map[string]struct{}, len(variables))
	for _, code := range variables {
		allowed[code] = struct{}{}
		value, ok := values[code]
		if !ok {
			return "", nil, smsInputError("缺少短信模板变量：" + code)
		}
		if len(value) > 512 {
			return "", nil, smsInputError("短信模板变量值过长：" + code)
		}
	}
	for code := range values {
		if _, ok := allowed[code]; !ok {
			return "", nil, smsInputError("短信参数包含模板未使用的变量：" + code)
		}
	}
	rendered := smsTemplateTokenRegex.ReplaceAllStringFunc(content, func(token string) string {
		match := smsTemplateTokenRegex.FindStringSubmatch(token)
		return values[match[1]]
	})
	if len([]rune(rendered)) > 1000 {
		return "", nil, smsInputError("渲染后的短信内容过长")
	}
	return rendered, variables, nil
}

func (s *sSMS) Preview(ctx context.Context, input *model.SmsPreviewInput) (*model.SmsPreviewOutput, error) {
	tenantID := tenantIdFromContext(ctx)
	output := &model.SmsPreviewOutput{}
	err := Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var template entity.SmsTemplate
		if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{Id: input.TemplateId, TenantId: tenantID}).Scan(&template); err != nil && !isNoRowsError(err) {
			return err
		}
		if template.Id == 0 {
			return smsInputError("短信模板不存在")
		}
		values := copyStringMap(input.Variables)
		for _, code := range smsTemplateVariables(template.Content) {
			if _, ok := values[code]; ok {
				continue
			}
			var variable entity.SmsVariable
			if err := dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{TenantId: tenantID, Code: code}).Scan(&variable); err != nil && !isNoRowsError(err) {
				return err
			}
			if variable.Id == 0 {
				return smsInputError("模板包含未登记变量：" + code)
			}
			values[code] = variable.Example
		}
		rendered, variables, err := renderSmsTemplate(template.Content, values)
		if err != nil {
			return err
		}
		output.Content, output.Variables = rendered, variables
		return nil
	})
	return output, err
}

type smsPreparedSend struct {
	LogID              int64
	RequestID          string
	Provider           string
	TemplateCode       string
	ProviderTemplateID string
	Signature          string
	Content            string
	Variables          map[string]string
	Status             string
	SkipProvider       bool
}

func (s *sSMS) Send(ctx context.Context, input *model.SmsSendInput) (*model.SmsSendOutput, error) {
	return s.sendForNotification(ctx, input, nil)
}
func (s *sSMS) sendForNotification(ctx context.Context, input *model.SmsSendInput, channel *model.NotificationChannelInput) (*model.SmsSendOutput, error) {
	requestID := strings.TrimSpace(input.RequestId)
	if err := validateSmsRequestID(requestID); err != nil {
		return nil, err
	}
	phone := strings.TrimSpace(input.Phone)
	if err := validateOptionalPhone(phone); err != nil {
		return nil, err
	}
	if phone == "" {
		return nil, smsInputError("手机号不能为空")
	}
	tenantID := tenantIdFromContext(ctx)
	prepared := smsPreparedSend{LogID: utility.GenID(), RequestID: requestID, Variables: copyStringMap(input.Variables)}
	err := Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		key, err := jobpayload.Key(ctx)
		if err != nil {
			return err
		}
		phoneHash := hashSMSPhone(key, phone)
		useExisting := func(existing *entity.SmsSendLog) error {
			if !smsSendPayloadMatches(existing, input.TemplateId, phoneHash, prepared.Variables) {
				return smsInputError("短信发送幂等键已被其他请求使用")
			}
			if existing.Status == "sending" && existing.CreatedAt != nil &&
				existing.CreatedAt.Before(gtime.New(time.Now().Add(-smsSendingRecoveryAge))) {
				result, updateErr := dao.SmsSendLog.Ctx(ctx).TX(tx).
					Where(do.SmsSendLog{Id: existing.Id, TenantId: tenantID, RequestId: requestID, Status: "sending"}).
					Data(do.SmsSendLog{Status: "unknown", Error: "短信发送结果超时未确认，需要与供应商对账"}).Update()
				if updateErr != nil {
					return updateErr
				}
				if updateErr = requireSingleSmsLogRow(result, "短信发送状态已变化，请重新查询"); updateErr != nil {
					return updateErr
				}
				existing.Status = "unknown"
			}
			prepared.LogID, prepared.Status, prepared.SkipProvider = existing.Id, existing.Status, true
			return nil
		}

		var existing entity.SmsSendLog
		if err = dao.SmsSendLog.Ctx(ctx).TX(tx).
			Where(do.SmsSendLog{TenantId: tenantID, RequestId: requestID}).LockUpdate().Scan(&existing); err != nil && !isNoRowsError(err) {
			return err
		}
		if existing.Id != 0 {
			return useExisting(&existing)
		}

		var template entity.SmsTemplate
		if err = dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{Id: input.TemplateId, TenantId: tenantID, Status: consts.StatusEnabled}).Scan(&template); err != nil && !isNoRowsError(err) {
			return err
		}
		if template.Id == 0 {
			return smsInputError("短信模板不存在或已停用")
		}
		if err := validateSmsTemplateVariablesTx(ctx, tx, tenantID, template.Content, true); err != nil {
			return err
		}
		rendered, _, err := renderSmsTemplate(template.Content, prepared.Variables)
		if err != nil {
			return err
		}
		prepared.Provider = strings.ToLower(strings.TrimSpace(Config().RuntimeStringForTenantTx(ctx, tx, tenantID, "sms.provider", "", smsProviderMock)))
		if channel != nil {
			prepared.Provider = smsProviderHTTP
		}
		if prepared.Provider != smsProviderMock && prepared.Provider != smsProviderHTTP {
			return smsInputError("短信网关配置无效")
		}
		prepared.TemplateCode, prepared.ProviderTemplateID = template.Code, template.ProviderTemplateId
		prepared.Signature, prepared.Content = template.Signature, rendered
		insertResult, err := dao.SmsSendLog.Ctx(ctx).TX(tx).Data(do.SmsSendLog{Id: prepared.LogID, TenantId: tenantID,
			RequestId: requestID, TemplateId: template.Id, TemplateCode: template.Code, PhoneMasked: maskSMSPhone(phone), PhoneHash: phoneHash,
			TemplateSnapshot: rendered, Variables: gjson.New(prepared.Variables), Provider: prepared.Provider, Status: "sending",
			CreatedBy: userIdFromContext(ctx)}).InsertIgnore()
		if err != nil {
			return err
		}
		inserted, err := insertResult.RowsAffected()
		if err != nil {
			return err
		}
		if inserted == 1 {
			prepared.Status = "sending"
			return nil
		}
		if err = dao.SmsSendLog.Ctx(ctx).TX(tx).
			Where(do.SmsSendLog{TenantId: tenantID, RequestId: requestID}).LockUpdate().Scan(&existing); err != nil && !isNoRowsError(err) {
			return err
		}
		if existing.Id == 0 {
			return smsInputError("短信发送请求冲突，请稍后重试")
		}
		return useExisting(&existing)
	})
	if err != nil {
		// Provider has not been called. Notification retries can safely treat
		// missing/disabled templates and transaction failures as definite failure.
		if channel != nil {
			return &model.SmsSendOutput{Status: "failed"}, err
		}
		return nil, err
	}
	if prepared.SkipProvider {
		return &model.SmsSendOutput{LogId: prepared.LogID, Status: prepared.Status}, nil
	}

	var messageID string
	var sendErr error
	if channel == nil {
		messageID, sendErr = sendSMSWithConfiguredProvider(ctx, prepared, phone)
	} else {
		messageID, sendErr = sendSMSHTTPWithConfig(ctx, prepared, phone, channel.Endpoint, channel.Token, 10*time.Second)
	}
	status := "sent"
	publicError := ""
	if sendErr != nil {
		status = "failed"
		if smsDeliveryOutcomeUnknown(sendErr) {
			status = "unknown"
		}
		publicError = smsSafeError(sendErr)
	}
	finishErr := Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		data := do.SmsSendLog{Status: status, ProviderMessageId: messageID, Error: publicError}
		if status == "sent" {
			data.SentAt = gtime.Now()
		}
		result, err := dao.SmsSendLog.Ctx(ctx).TX(tx).
			Where(do.SmsSendLog{Id: prepared.LogID, TenantId: tenantID, RequestId: requestID, Status: "sending"}).
			Data(data).Update()
		if err != nil {
			return err
		}
		return requireSingleSmsLogRow(result, "短信发送状态已变化，请重新查询")
	})
	if finishErr != nil {
		return nil, finishErr
	}
	if sendErr != nil {
		if status == "unknown" {
			return &model.SmsSendOutput{LogId: prepared.LogID, Status: status}, gerror.NewCode(gcode.CodeInternalError, "短信发送结果未确认，请勿重复提交，请在发送日志中对账")
		}
		return &model.SmsSendOutput{LogId: prepared.LogID, Status: status}, gerror.NewCode(gcode.CodeInternalError, "短信发送失败，请在发送日志中查看")
	}
	return &model.SmsSendOutput{LogId: prepared.LogID, Status: status}, nil
}

func smsSendPayloadMatches(existing *entity.SmsSendLog, templateID int64, phoneHash string, variables map[string]string) bool {
	if existing == nil || existing.TemplateId != templateID || existing.PhoneHash != phoneHash {
		return false
	}
	stored := smsVariablesFromJSON(existing.Variables)
	if len(stored) != len(variables) {
		return false
	}
	for key, value := range variables {
		if stored[key] != value {
			return false
		}
	}
	return true
}

type smsDeliveryUnknownError struct {
	err error
}

func (e *smsDeliveryUnknownError) Error() string { return e.err.Error() }
func (e *smsDeliveryUnknownError) Unwrap() error { return e.err }

func smsUnknownDelivery(err error) error {
	return &smsDeliveryUnknownError{err: err}
}

func smsDeliveryOutcomeUnknown(err error) bool {
	var unknown *smsDeliveryUnknownError
	return errors.As(err, &unknown)
}

func sendSMSWithConfiguredProvider(ctx context.Context, prepared smsPreparedSend, phone string) (string, error) {
	switch prepared.Provider {
	case smsProviderMock:
		if mode := strings.ToLower(strings.TrimSpace(gmode.Mode())); mode == "product" || mode == "production" {
			return "", fmt.Errorf("mock SMS provider is disabled in production")
		}
		return fmt.Sprintf("mock-%d", prepared.LogID), nil
	case smsProviderHTTP:
		return sendSMSHTTP(ctx, prepared, phone)
	default:
		return "", fmt.Errorf("unsupported SMS provider")
	}
}

func sendSMSHTTP(ctx context.Context, prepared smsPreparedSend, phone string) (string, error) {
	endpoint := strings.TrimSpace(g.Cfg().MustGet(ctx, "sms.http.endpoint", "").String())
	token := strings.TrimSpace(g.Cfg().MustGet(ctx, "sms.http.token", "").String())
	timeout := time.Duration(g.Cfg().MustGet(ctx, "sms.http.timeoutSeconds", 10).Int()) * time.Second
	return sendSMSHTTPWithConfig(ctx, prepared, phone, endpoint, token, timeout)
}
func sendSMSHTTPWithConfig(ctx context.Context, prepared smsPreparedSend, phone, endpoint, token string, timeout time.Duration) (string, error) {
	if endpoint == "" || token == "" {
		return "", fmt.Errorf("SMS HTTP provider configuration is incomplete")
	}
	policy, err := outboundhttp.NewPolicy(
		g.Cfg().MustGet(ctx, "security.outboundHttp.allowedPrivateOrigins").Strings(),
		g.Cfg().MustGet(ctx, "security.outboundHttp.allowedPrivateCidrs").Strings(),
	)
	if err != nil {
		return "", err
	}
	if err = policy.ValidateURL(ctx, endpoint); err != nil {
		return "", fmt.Errorf("SMS endpoint is unsafe")
	}
	return sendSMSHTTPRequest(ctx, outboundhttp.NewClient(policy, timeout), prepared, phone, endpoint, token)
}

func sendSMSHTTPRequest(ctx context.Context, client *http.Client, prepared smsPreparedSend, phone, endpoint, token string) (string, error) {
	payload, err := json.Marshal(map[string]any{"phone": phone, "templateCode": prepared.TemplateCode,
		"providerTemplateId": prepared.ProviderTemplateID, "signature": prepared.Signature,
		"content": prepared.Content, "variables": prepared.Variables})
	if err != nil {
		return "", fmt.Errorf("encode SMS request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("create SMS request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Idempotency-Key", "sms-"+prepared.RequestID)
	response, err := client.Do(request)
	if err != nil {
		return "", smsUnknownDelivery(fmt.Errorf("SMS HTTP request failed"))
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, smsResponseMaxSize+1))
	if err != nil || len(body) > smsResponseMaxSize {
		return "", smsUnknownDelivery(fmt.Errorf("SMS HTTP response is invalid"))
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		if response.StatusCode >= http.StatusInternalServerError {
			return "", smsUnknownDelivery(fmt.Errorf("SMS HTTP provider returned non-success status"))
		}
		return "", fmt.Errorf("SMS HTTP provider returned non-success status")
	}
	var result struct {
		MessageID string `json:"messageId"`
	}
	if len(body) > 0 && json.Unmarshal(body, &result) != nil {
		return "", smsUnknownDelivery(fmt.Errorf("SMS HTTP response is invalid"))
	}
	return strings.TrimSpace(result.MessageID), nil
}

func (s *sSMS) LogList(ctx context.Context, input *model.SmsLogListInput) (*model.SmsLogListOutput, error) {
	createdRange, err := parseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantID := tenantIdFromContext(ctx)
	output := &model.SmsLogListOutput{Items: []model.SmsLogItem{}}
	err = Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		query := dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: tenantID})
		if input.TemplateCode != "" {
			query = query.Where(do.SmsSendLog{TemplateCode: strings.TrimSpace(input.TemplateCode)})
		}
		if input.Status != "" {
			query = query.Where(do.SmsSendLog{Status: strings.TrimSpace(input.Status)})
		}
		if phone := strings.TrimSpace(input.Phone); phone != "" {
			key, err := jobpayload.Key(ctx)
			if err != nil {
				return err
			}
			query = query.Where(do.SmsSendLog{PhoneHash: hashSMSPhone(key, phone)})
		}
		query = createdRange.apply(query, "created_at")
		if input.RequestId != "" {
			query = query.Where("request_id", strings.TrimSpace(input.RequestId))
		}
		filters, err := listfilter.Prepare(ctx, tx, tenantID, "smsLog", input.Filters, nil)
		if err != nil {
			return err
		}
		query = filters.Apply(query)
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		var rows []entity.SmsSendLog
		if err = query.Order("created_at DESC,id DESC").Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			output.Items = append(output.Items, model.SmsLogItem{Id: row.Id, RequestId: row.RequestId, TemplateId: row.TemplateId,
				TemplateCode: row.TemplateCode, PhoneMasked: row.PhoneMasked, TemplateSnapshot: row.TemplateSnapshot,
				Variables: smsVariablesFromJSON(row.Variables), Provider: row.Provider, ProviderMessageId: row.ProviderMessageId,
				Status: row.Status, Error: row.Error, SentAt: formatGTime(row.SentAt), CreatedAt: formatGTime(row.CreatedAt)})
		}
		return nil
	})
	return output, err
}

func copyStringMap(values map[string]string) map[string]string {
	result := make(map[string]string, len(values))
	for key, value := range values {
		result[strings.TrimSpace(key)] = value
	}
	return result
}

func smsVariablesFromJSON(value *gjson.Json) map[string]string {
	result := map[string]string{}
	if value == nil {
		return result
	}
	for key, item := range value.Map() {
		result[key] = fmt.Sprint(item)
	}
	return result
}

func normalizeSMSPhone(phone string) string {
	var builder strings.Builder
	for _, char := range strings.TrimSpace(phone) {
		if char >= '0' && char <= '9' || char == '+' {
			builder.WriteRune(char)
		}
	}
	return builder.String()
}

func maskSMSPhone(phone string) string {
	runes := []rune(normalizeSMSPhone(phone))
	if len(runes) <= 4 {
		return strings.Repeat("*", len(runes))
	}
	prefix := 2
	suffix := 2
	if len(runes) >= 10 {
		prefix, suffix = 3, 4
	}
	return string(runes[:prefix]) + strings.Repeat("*", len(runes)-prefix-suffix) + string(runes[len(runes)-suffix:])
}

func hashSMSPhone(key []byte, phone string) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(normalizeSMSPhone(phone)))
	return hex.EncodeToString(mac.Sum(nil))
}

func smsSafeError(err error) string {
	value := safelog.DiagnosticError(err)
	if len(value) > 500 {
		value = value[:500]
	}
	return value
}
