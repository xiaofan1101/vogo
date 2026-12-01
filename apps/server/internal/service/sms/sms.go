package sms

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/fieldpolicy"
	"vogo/internal/listfilter"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/jobpayload"
	"vogo/internal/security/outboundhttp"
	"vogo/internal/security/safelog"
	"vogo/internal/service/audituser"
	notificationchannel "vogo/internal/service/notification/channel"
	"vogo/internal/tenancy"
	"vogo/internal/utility/batchids"
	phonevalidation "vogo/internal/validation/phone"
	"vogo/internal/viewtime"
	"vogo/utility"
)

const (
	SmsProviderHTTP       = "http"
	smsResponseMaxSize    = 64 * 1024
	SmsSendingRecoveryAge = 15 * time.Minute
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

// 后台手动发送的额度：同一号码每小时最多 5 条、每天最多 10 条，整个租户每天最多 1000 条。数值沿用会员验证码短信配置的默认值
// （tenant_member_sms_config 的 hour_limit、day_limit、tenant_day_limit），按滚动窗口统计手动发送的记录。
const (
	manualSmsPhoneHourLimit = 5
	manualSmsPhoneDayLimit  = 10
	manualSmsTenantDayLimit = 1000
)

// SystemSmsRequestID 是系统发送（通知投递、会员验证码）写入发送记录的请求标识：以 "sys:" 开头、冒号分隔，
// 手动发送的请求标识只能含字母、数字、下划线和短横线，无法预先占用这些标识。
func SystemSmsRequestID(kind string, ids ...int64) string {
	requestID := "sys:" + kind
	for _, id := range ids {
		requestID += ":" + strconv.FormatInt(id, 10)
	}
	return requestID
}

func ValidateSmsRequestID(requestID string) error {
	if !smsRequestIDPattern.MatchString(requestID) {
		return smsInputError("短信发送幂等键格式无效")
	}
	return nil
}

func (s *sSMS) TemplateList(ctx context.Context, input *model.SmsTemplateListInput) (*model.SmsTemplateListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	output := &model.SmsTemplateListOutput{Items: []model.SmsTemplateItem{}}
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		query := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenantID})
		if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "name ILIKE ? OR code ILIKE ?"), "%"+keyword+"%", "%"+keyword+"%")
		}
		if input.Status > 0 {
			query = query.Where(do.SmsTemplate{Status: input.Status})
		}
		query = createdRange.Apply(query, "created_at")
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
	// 新建只认 id=0：负数会走新建分支、用客户端给的主键入库，之后启停、删除都因 ID 无效被拒，记录无法清理。
	if input.Id < 0 {
		return 0, smsInputError("短信模板 ID 无效")
	}
	if input.Status != consts.StatusEnabled && input.Status != consts.StatusDisabled {
		return 0, smsInputError("短信模板状态无效")
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	templateID := input.Id
	if templateID == 0 {
		templateID = utility.GenID()
	}
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if err := ValidateSmsTemplateVariablesTx(ctx, tx, tenantID, input.Content, false); err != nil {
			return err
		}
		data := do.SmsTemplate{Code: input.Code, Name: input.Name, Content: input.Content,
			ProviderTemplateId: strings.TrimSpace(input.ProviderTemplateId), Signature: strings.TrimSpace(input.Signature),
			Status: input.Status, Remark: input.Remark, UpdatedBy: bizctx.UserID(ctx)}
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
		data.Id, data.TenantId, data.CreatedBy = templateID, tenantID, bizctx.UserID(ctx)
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
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			if _, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{Id: id, TenantId: tenantID}).
				Data(do.SmsTemplate{DeletedBy: bizctx.UserID(ctx)}).Update(); err != nil {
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
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenantID}).WhereIn("id", ids).
			Data(do.SmsTemplate{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update()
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
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	output := &model.SmsVariableListOutput{Items: []model.SmsVariableItem{}}
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		query := dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{TenantId: tenantID})
		if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "name ILIKE ? OR code ILIKE ?"), "%"+keyword+"%", "%"+keyword+"%")
		}
		if input.Status > 0 {
			query = query.Where(do.SmsVariable{Status: input.Status})
		}
		query = createdRange.Apply(query, "created_at")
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
	if input.Id < 0 {
		return 0, smsInputError("短信变量 ID 无效")
	}
	if input.Status != consts.StatusEnabled && input.Status != consts.StatusDisabled {
		return 0, smsInputError("短信变量状态无效")
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	variableID := input.Id
	if variableID == 0 {
		variableID = utility.GenID()
	}
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		data := do.SmsVariable{Code: input.Code, Name: input.Name, Example: input.Example, Status: input.Status,
			Remark: input.Remark, UpdatedBy: bizctx.UserID(ctx)}
		if input.Id > 0 {
			var current entity.SmsVariable
			if err := dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{Id: input.Id, TenantId: tenantID}).
				LockUpdate().Scan(&current); err != nil && !dbmodel.IsNoRows(err) {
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
		data.Id, data.TenantId, data.CreatedBy = variableID, tenantID, bizctx.UserID(ctx)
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
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			var variable entity.SmsVariable
			if err := dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{Id: id, TenantId: tenantID}).
				LockUpdate().Scan(&variable); err != nil && !dbmodel.IsNoRows(err) {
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
				Data(do.SmsVariable{DeletedBy: bizctx.UserID(ctx)}).Update(); err != nil {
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
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		// 与保存接口一致：被模板引用的变量不能停用。锁住变量行后再检查，模板保存时也锁同一行，两者互斥。
		if status == consts.StatusDisabled {
			var variables []entity.SmsVariable
			if err := dao.SmsVariable.Ctx(ctx).TX(tx).Fields("id,code").Where(do.SmsVariable{TenantId: tenantID}).WhereIn("id", ids).
				LockUpdate().Scan(&variables); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			for _, variable := range variables {
				referenced, err := smsVariableReferencedTx(ctx, tx, tenantID, variable.Code)
				if err != nil {
					return err
				}
				if referenced {
					return smsInputError("短信变量仍被模板引用，不能停用：" + variable.Code)
				}
			}
		}
		result, err := dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{TenantId: tenantID}).WhereIn("id", ids).
			Data(do.SmsVariable{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update()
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

func SmsTemplateVariables(content string) []string {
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

func ValidateSmsTemplateVariablesTx(ctx context.Context, tx gdb.TX, tenantID, content string, enabledOnly bool) error {
	codes := SmsTemplateVariables(content)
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
		for _, variable := range SmsTemplateVariables(template.Content) {
			if variable == code {
				return true, nil
			}
		}
	}
	return false, nil
}

// smsVariableValueMaxBytes 是单个变量值的上限。
const smsVariableValueMaxBytes = 512

// smsVariableLinkMarkers 是变量值里不允许出现的链接写法：链接要写在模板正文里，由模板管理员审定。
var smsVariableLinkMarkers = []string{"http://", "https://", "www."}

// ValidateSmsVariableValue 校验一个短信变量值。模板正文由模板管理员审定，变量值由发送人或公告发布人填写：
// 不允许换行、控制字符和格式控制符（含改变文字方向、零宽字符），也不允许链接，否则只有发送权限的人能借已审定的模板
// 发出任意正文或冒充第二个签名。
func ValidateSmsVariableValue(code, value string) error {
	if len(value) > smsVariableValueMaxBytes {
		return smsInputError("短信模板变量值过长：" + code)
	}
	for _, char := range value {
		if unicode.IsControl(char) || unicode.Is(unicode.Cf, char) {
			return smsInputError("短信模板变量值不能包含换行或控制字符：" + code)
		}
	}
	lower := strings.ToLower(value)
	for _, marker := range smsVariableLinkMarkers {
		if strings.Contains(lower, marker) {
			return smsInputError("短信模板变量值不能包含链接，链接请写在模板正文中：" + code)
		}
	}
	return nil
}

func RenderSmsTemplate(content string, values map[string]string) (string, []string, error) {
	variables := SmsTemplateVariables(content)
	allowed := make(map[string]struct{}, len(variables))
	for _, code := range variables {
		allowed[code] = struct{}{}
		value, ok := values[code]
		if !ok {
			return "", nil, smsInputError("缺少短信模板变量：" + code)
		}
		if err := ValidateSmsVariableValue(code, value); err != nil {
			return "", nil, err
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
	tenantID := bizctx.TenantIDOrDefault(ctx)
	output := &model.SmsPreviewOutput{}
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var template entity.SmsTemplate
		if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{Id: input.TemplateId, TenantId: tenantID}).Scan(&template); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if template.Id == 0 {
			return smsInputError("短信模板不存在")
		}
		values := copyStringMap(input.Variables)
		for _, code := range SmsTemplateVariables(template.Content) {
			if _, ok := values[code]; ok {
				continue
			}
			var variable entity.SmsVariable
			if err := dao.SmsVariable.Ctx(ctx).TX(tx).Where(do.SmsVariable{TenantId: tenantID, Code: code}).Scan(&variable); err != nil && !dbmodel.IsNoRows(err) {
				return err
			}
			if variable.Id == 0 {
				return smsInputError("模板包含未登记变量：" + code)
			}
			values[code] = variable.Example
		}
		rendered, variables, err := RenderSmsTemplate(template.Content, values)
		if err != nil {
			return err
		}
		output.Content, output.Variables = rendered, variables
		return nil
	})
	return output, err
}

type SmsPreparedSend struct {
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
	return s.SendForNotification(ctx, input, nil)
}
func (s *sSMS) SendForNotification(ctx context.Context, input *model.SmsSendInput, channel *model.NotificationChannelInput) (*model.SmsSendOutput, error) {
	// A caller-owned transaction would delay the sending intent commit until
	// after the provider call, and roll it back on an unknown delivery outcome.
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return nil, fmt.Errorf("SMS delivery cannot run inside a transaction")
	}
	requestID := strings.TrimSpace(input.RequestId)
	if err := ValidateSmsRequestID(requestID); err != nil {
		return nil, err
	}
	phone := strings.TrimSpace(input.Phone)
	if err := phonevalidation.ValidateOptionalPhone(phone); err != nil {
		return nil, err
	}
	if phone == "" {
		return nil, smsInputError("手机号不能为空")
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	prepared := SmsPreparedSend{LogID: utility.GenID(), RequestID: requestID, Variables: copyStringMap(input.Variables)}
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		key, err := jobpayload.Key(ctx)
		if err != nil {
			return err
		}
		phoneHash := HashSMSPhone(key, phone)
		useExisting := func(existing *entity.SmsSendLog) error {
			// 只复用自己的请求：别人用过的请求标识一律拒绝，不比对号码，否则重放别人的标识、换一个猜测的号码，
			// 就能从“复用成功”和“被拒”判断该号码是否收过短信。系统发送（通知、会员）的操作人都是 0。
			if existing.CreatedBy != bizctx.UserID(ctx) ||
				!smsSendPayloadMatches(existing, input.TemplateId, phoneHash, prepared.Variables) {
				return smsInputError("短信发送幂等键已被其他请求使用")
			}
			if existing.Status == "sending" && existing.CreatedAt != nil &&
				existing.CreatedAt.Before(gtime.New(time.Now().Add(-SmsSendingRecoveryAge))) {
				result, updateErr := dao.SmsSendLog.Ctx(ctx).TX(tx).
					Where(do.SmsSendLog{Id: existing.Id, TenantId: tenantID, RequestId: requestID, Status: "sending"}).
					Data(do.SmsSendLog{Status: "unknown", Error: "短信发送结果超时未确认，需要与供应商对账"}).Update()
				if updateErr != nil {
					return updateErr
				}
				if updateErr = dbmodel.RequireSingleRow(result, "短信发送状态已变化，请重新查询"); updateErr != nil {
					return updateErr
				}
				existing.Status = "unknown"
			}
			prepared.LogID, prepared.Status, prepared.SkipProvider = existing.Id, existing.Status, true
			return nil
		}

		var existing entity.SmsSendLog
		if err = dao.SmsSendLog.Ctx(ctx).TX(tx).
			Where(do.SmsSendLog{TenantId: tenantID, RequestId: requestID}).LockUpdate().Scan(&existing); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if existing.Id != 0 {
			return useExisting(&existing)
		}

		var template entity.SmsTemplate
		if err = dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{Id: input.TemplateId, TenantId: tenantID, Status: consts.StatusEnabled}).Scan(&template); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		if template.Id == 0 {
			return smsInputError("短信模板不存在或已停用")
		}
		if err := ValidateSmsTemplateVariablesTx(ctx, tx, tenantID, template.Content, true); err != nil {
			return err
		}
		rendered, _, err := RenderSmsTemplate(template.Content, prepared.Variables)
		if err != nil {
			return err
		}
		if channel == nil {
			if err := reserveManualSmsQuotaTx(ctx, tx, tenantID, phoneHash); err != nil {
				return err
			}
			_, config, err := notificationchannel.NotificationChannelTx(ctx, tx, tenantID, "sms")
			if err != nil {
				return err
			}
			if config.Status != consts.StatusEnabled {
				return smsInputError("请先在通知中心配置并启用短信渠道")
			}
			if err := notificationchannel.ValidateNotificationChannel(config); err != nil {
				return err
			}
			channel = &config
		}
		prepared.Provider = SmsProviderHTTP
		prepared.TemplateCode, prepared.ProviderTemplateID = template.Code, template.ProviderTemplateId
		prepared.Signature, prepared.Content = template.Signature, rendered
		insertResult, err := dao.SmsSendLog.Ctx(ctx).TX(tx).Data(do.SmsSendLog{Id: prepared.LogID, TenantId: tenantID,
			RequestId: requestID, TemplateId: template.Id, TemplateCode: template.Code, PhoneMasked: MaskSMSPhone(phone), PhoneHash: phoneHash,
			TemplateSnapshot: rendered, Variables: gjson.New(prepared.Variables), Provider: prepared.Provider, Status: "sending",
			CreatedBy: bizctx.UserID(ctx)}).InsertIgnore()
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
			Where(do.SmsSendLog{TenantId: tenantID, RequestId: requestID}).LockUpdate().Scan(&existing); err != nil && !dbmodel.IsNoRows(err) {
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

	messageID, sendErr := SendSMSHTTPWithConfig(ctx, prepared, phone, channel.Endpoint, channel.Token, 10*time.Second)
	status := "sent"
	publicError := ""
	if sendErr != nil {
		status = "failed"
		if SmsDeliveryOutcomeUnknown(sendErr) {
			status = "unknown"
		}
		publicError = smsSafeError(sendErr)
	}
	// Persist the outcome even if the client disconnects while the gateway is
	// responding. Keep tracing/tenant values, but bound this independent cleanup.
	finishCtx, cancelFinish := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelFinish()
	finishErr := tenancy.Service().WithTenantContext(finishCtx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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
		return dbmodel.RequireSingleRow(result, "短信发送状态已变化，请重新查询")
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

// reserveManualSmsQuotaTx 在写入发送记录的同一事务里检查后台手动发送的额度。按租户串行化手动发送，计数准确；
// 系统发送（请求标识以 sys: 开头的通知投递和会员验证码）不计入，它们各有自己的收件人范围或额度。
func reserveManualSmsQuotaTx(ctx context.Context, tx gdb.TX, tenantID, phoneHash string) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantID+":sms-manual-send"); err != nil {
		return err
	}
	now := time.Now()
	manual := func() *gdb.Model {
		return dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: tenantID}).WhereNotLike("request_id", "sys:%")
	}
	for _, quota := range []struct {
		phone bool
		since time.Duration
		limit int
	}{
		{true, time.Hour, manualSmsPhoneHourLimit},
		{true, 24 * time.Hour, manualSmsPhoneDayLimit},
		{false, 24 * time.Hour, manualSmsTenantDayLimit},
	} {
		query := manual().WhereGTE("created_at", now.Add(-quota.since))
		if quota.phone {
			query = query.Where(do.SmsSendLog{PhoneHash: phoneHash})
		}
		count, err := query.Count()
		if err != nil {
			return err
		}
		if count >= quota.limit {
			return smsInputError("短信发送过于频繁，请稍后再试")
		}
	}
	return nil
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

func SmsDeliveryOutcomeUnknown(err error) bool {
	var unknown *smsDeliveryUnknownError
	return errors.As(err, &unknown)
}

func SendSMSHTTPWithConfig(ctx context.Context, prepared SmsPreparedSend, phone, endpoint, token string, timeout time.Duration) (string, error) {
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

func sendSMSHTTPRequest(ctx context.Context, client *http.Client, prepared SmsPreparedSend, phone, endpoint, token string) (string, error) {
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
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	output := &model.SmsLogListOutput{Items: []model.SmsLogItem{}}
	err = tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		query := dao.SmsSendLog.Ctx(ctx).TX(tx).Where(do.SmsSendLog{TenantId: tenantID})
		if input.TemplateCode != "" {
			query = query.Where(do.SmsSendLog{TemplateCode: strings.TrimSpace(input.TemplateCode)})
		}
		if input.Status != "" {
			query = query.Where(do.SmsSendLog{Status: strings.TrimSpace(input.Status)})
		}
		// 按脱敏后的号码比对：查询能匹配到的不超过列表里本来就看得到的信息，不能逐个试中间几位、借精确匹配还原完整号码。
		if phone := strings.TrimSpace(input.Phone); phone != "" {
			query = query.Where(do.SmsSendLog{PhoneMasked: MaskSMSPhone(phone)})
		}
		query = createdRange.Apply(query, "created_at")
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
				Status: row.Status, Error: row.Error, SentAt: viewtime.Format(row.SentAt), CreatedAt: viewtime.Format(row.CreatedAt)})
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

func MaskSMSPhone(phone string) string {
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

func HashSMSPhone(key []byte, phone string) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(normalizeSMSPhone(phone)))
	return hex.EncodeToString(mac.Sum(nil))
}

// smsSafeError 是写入发送记录、展示给前端的错误：不带堆栈和 SQL，单行，最多 500 个字符。
func smsSafeError(err error) string {
	return safelog.PublicError(err, 500)
}
