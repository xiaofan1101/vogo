package sms

import (
	"context"
	"fmt"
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

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/envelope"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/logforward"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	smsprovider "vogo/internal/library/sms"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/audituser"
	notificationchannel "vogo/internal/service/notification/channel"
	"vogo/utility/batchids"
	phonevalidation "vogo/utility/phone"
	"vogo/utility/snowflake"
	"vogo/utility/viewtime"
)

const (
	SmsSendingRecoveryAge = 15 * time.Minute
	// smsProviderTimeout 是调用短信服务商的超时时间。
	smsProviderTimeout = 10 * time.Second
)

var (
	smsCodePattern        = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)
	smsRequestIDPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
	smsTemplateTokenRegex = regexp.MustCompile(`\{\{\s*([a-z][a-z0-9_.-]{0,63})\s*\}\}`)

	// 系统发送的请求标识格式，与 sms_send_log 的 chk_sms_send_log_request_id 约束一致。
	smsSystemRequestIDPattern = regexp.MustCompile(`^sys:[a-z]+(:[0-9]+)+$`)
)

type Service struct{}

func New() *Service { return &Service{} }

// smsInputError 创建短信模块的输入报错；key 是翻译表里的编码（sms.*）。
func smsInputError(key string, params ...i18n.Params) error {
	return inputerror.Invalid(key, params...)
}

// 后台手动发送的额度：同一号码每小时最多 5 条、每天最多 10 条，整个租户每天最多 1000 条。数值沿用会员验证码短信配置的默认值
// （会员短信登录配置的每号码每小时、每号码每天、每租户每天上限），按滚动窗口统计手动发送的记录。
const (
	manualSmsPhoneHourLimit = 5
	manualSmsPhoneDayLimit  = 10
	manualSmsTenantDayLimit = 1000
)

// SystemSmsRequestID 是系统发送（通知投递、会员验证码）写入发送记录的请求标识：以 "sys:" 开头、冒号分隔，
// 手动发送的请求标识只能含字母、数字、下划线和短横线，无法预先占用这些标识。
// resultWriteTimeout 是后台手动发送写回结果最多等多久（手动发送自己管理事务，外面没有事务）。
const resultWriteTimeout = 5 * time.Second

// ResultWriteContext 返回系统发送（验证码、会员短信）写回发送结果用的上下文：短信已经发出去了，客户端断开（请求被取消）
// 也要把结果写回，否则发送记录一直停在「发送中」；保留链路、租户等值。不另设可取消的超时：调用方外面可能还有事务，
// 写回会并入它，取消派生出来的上下文会连累外面的事务；写回的耗时由语句超时兜底。
func ResultWriteContext(ctx context.Context) context.Context {
	return context.WithoutCancel(ctx)
}

func SystemSmsRequestID(kind string, ids ...int64) string {
	requestID := "sys:" + kind
	for _, id := range ids {
		requestID += ":" + strconv.FormatInt(id, 10)
	}
	return requestID
}

func ValidateSmsRequestID(requestID string) error {
	if !smsRequestIDPattern.MatchString(requestID) {
		return smsInputError("sms.request_id_invalid")
	}
	return nil
}

func (s *Service) TemplateList(ctx context.Context, input *model.SmsTemplateListInput) (*model.SmsTemplateListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	output := &model.SmsTemplateListOutput{Items: []model.SmsTemplateItem{}}
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		query := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenantID})
		if keyword := strings.TrimSpace(input.Keyword); keyword != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "name ILIKE ? OR code ILIKE ?"), pgmodel.LikeContains(keyword), pgmodel.LikeContains(keyword))
		}
		if input.Status > 0 {
			query = query.Where(do.SmsTemplate{Status: input.Status})
		}
		query = createdRange.Apply(query, "created_at")
		if input.Signature != "" {
			query = query.Where(fieldpolicy.KeywordSQL(ctx, "signature ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(input.Signature)))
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
			Order(listfilter.Order(ctx, "smsTemplate", "", "created_at DESC, id DESC")).Limit((input.Page-1)*input.PageSize, input.PageSize).Scan(&output.Items); err != nil {
			return err
		}
		return audituser.FillTx(ctx, tx, tenantID, output.Items, func(item *model.SmsTemplateItem) *model.AuditInfo {
			return &item.AuditInfo
		})
	})
	return output, err
}

func prepareSmsTemplate(ctx context.Context, input *model.SmsTemplateCreateInput) (do.SmsTemplate, error) {
	input.Code = strings.ToLower(strings.TrimSpace(input.Code))
	input.Name = strings.TrimSpace(input.Name)
	input.Content = strings.TrimSpace(input.Content)
	if !smsCodePattern.MatchString(input.Code) || input.Name == "" || input.Content == "" {
		return do.SmsTemplate{}, smsInputError("sms.template_input_invalid")
	}

	if input.Status != consts.StatusEnabled && input.Status != consts.StatusDisabled {
		return do.SmsTemplate{}, smsInputError("sms.template_status_invalid")
	}
	return do.SmsTemplate{Code: input.Code, Name: input.Name, Content: input.Content,
		ProviderTemplateId: strings.TrimSpace(input.ProviderTemplateId), Signature: strings.TrimSpace(input.Signature),
		Status: input.Status, Remark: input.Remark, UpdatedBy: bizctx.UserID(ctx)}, nil
}

func (s *Service) TemplateCreate(ctx context.Context, input *model.SmsTemplateCreateInput) (int64, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	data, err := prepareSmsTemplate(ctx, input)
	if err != nil {
		return 0, err
	}
	templateID := snowflake.GenID()
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		data.Id, data.TenantId, data.CreatedBy = templateID, tenantID, bizctx.UserID(ctx)
		_, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
	return templateID, err
}

func (s *Service) TemplateUpdate(ctx context.Context, input *model.SmsTemplateUpdateInput) (int64, error) {
	if input.Id <= 0 {
		return 0, smsInputError("sms.template_id_invalid")
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	data, err := prepareSmsTemplate(ctx, &input.SmsTemplateCreateInput)
	if err != nil {
		return 0, err
	}
	templateID := input.Id
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		result, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{Id: input.Id, TenantId: tenantID}).Data(data).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected == 0 {
			return smsInputError("sms.template_not_found")
		}
		return nil
	})
	return templateID, err
}

// TemplateUsage 返回用着这个短信模板的功能名称（文案编码），没用返回空。有的功能把模板编号存在系统配置的 JSON 里
// （比如会员短信登录），删除前的引用检查只认表里的列查不到，由使用方在 init 里用 RegisterTemplateUsage 登记。
type TemplateUsage func(ctx context.Context, tx gdb.TX, tenantID string, templateID int64) (string, error)

var templateUsages []TemplateUsage

// RegisterTemplateUsage 登记一个会用到短信模板的功能，只在 init 里调用。
func RegisterTemplateUsage(usage TemplateUsage) {
	templateUsages = append(templateUsages, usage)
}

// ensureTemplateUnusedTx 模板正被某个功能用着时拒绝删除、停用：删了或停了，那个功能的短信就全发不出去，而且没有任何提示。
func ensureTemplateUnusedTx(ctx context.Context, tx gdb.TX, tenantID string, templateID int64) error {
	for _, usage := range templateUsages {
		feature, err := usage(ctx, tx, tenantID, templateID)
		if err != nil {
			return err
		}
		if feature != "" {
			return smsInputError("sms.template_in_use", i18n.Params{"feature": i18n.M(feature)})
		}
	}
	return nil
}

func (s *Service) TemplateDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			row, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{Id: id, TenantId: tenantID}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				continue
			}
			// 发送记录是历史引用，不拦。
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "sms_template", id, true); err != nil {
				return err
			}
			if err := ensureTemplateUnusedTx(ctx, tx, tenantID, id); err != nil {
				return err
			}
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

func (s *Service) TemplateStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return smsInputError("sms.template_status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		if status == consts.StatusDisabled {
			for _, id := range ids {
				if err := ensureTemplateUnusedTx(ctx, tx, tenantID, id); err != nil {
					return err
				}
			}
		}
		result, err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{TenantId: tenantID}).WhereIn("id", ids).
			Data(do.SmsTemplate{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update()
		if err != nil {
			return err
		}
		affected, _ := result.RowsAffected()
		if affected != int64(len(ids)) {
			return smsInputError("sms.templates_partially_missing")
		}
		return nil
	})
}

func SmsTemplateVariables(content string) []string {
	result := SmsTemplateVariablesInOrder(content)
	sort.Strings(result)
	return result
}

// SmsTemplateVariablesInOrder 按变量在模板内容里首次出现的顺序返回变量编码（去重）。
// 腾讯云短信模板用 {1}、{2} 按位置引用变量，发送时按这个顺序填 TemplateParamSet。
func SmsTemplateVariablesInOrder(content string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0)
	for _, match := range smsTemplateTokenRegex.FindAllStringSubmatch(content, -1) {
		if _, ok := seen[match[1]]; ok {
			continue
		}
		seen[match[1]] = struct{}{}
		result = append(result, match[1])
	}
	return result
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
		return smsInputError("sms.variable_value_too_long", i18n.Params{"name": code})
	}
	for _, char := range value {
		if unicode.IsControl(char) || unicode.Is(unicode.Cf, char) {
			return smsInputError("sms.variable_value_control_chars", i18n.Params{"name": code})
		}
	}
	lower := strings.ToLower(value)
	for _, marker := range smsVariableLinkMarkers {
		if strings.Contains(lower, marker) {
			return smsInputError("sms.variable_value_link", i18n.Params{"name": code})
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
			return "", nil, smsInputError("sms.variable_missing", i18n.Params{"name": code})
		}
		if err := ValidateSmsVariableValue(code, value); err != nil {
			return "", nil, err
		}
	}
	for code := range values {
		if _, ok := allowed[code]; !ok {
			return "", nil, smsInputError("sms.variable_unused", i18n.Params{"name": code})
		}
	}
	rendered := smsTemplateTokenRegex.ReplaceAllStringFunc(content, func(token string) string {
		match := smsTemplateTokenRegex.FindStringSubmatch(token)
		return values[match[1]]
	})
	if len([]rune(rendered)) > 1000 {
		return "", nil, smsInputError("sms.rendered_too_long")
	}
	return rendered, variables, nil
}

func (s *Service) Preview(ctx context.Context, input *model.SmsPreviewInput) (*model.SmsPreviewOutput, error) {
	tenantID := bizctx.TenantIDOrDefault(ctx)
	output := &model.SmsPreviewOutput{}
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var template entity.SmsTemplate
		if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{Id: input.TemplateId, TenantId: tenantID}).Scan(&template); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if template.Id == 0 {
			return smsInputError("sms.template_not_found")
		}
		// 没有填的变量在预览里显示为 [变量名]，提示发送时要填。
		values := copyStringMap(input.Variables)
		for _, code := range SmsTemplateVariables(template.Content) {
			if _, ok := values[code]; !ok {
				values[code] = "[" + code + "]"
			}
		}
		rendered, _, err := RenderSmsTemplate(template.Content, values)
		if err != nil {
			return err
		}
		// 变量按在正文里出现的顺序返回，手动发送的弹窗照这个顺序逐个显示输入框。
		output.Content, output.Variables = rendered, SmsTemplateVariablesInOrder(template.Content)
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
	// VariableOrder 是模板内容里变量首次出现的顺序，腾讯云按此顺序填 TemplateParamSet。
	VariableOrder []string
	Status        string
	SkipProvider  bool
}

// Send 后台手动发送一条短信。已经交给服务商的，失败和结果待确认都是这次发送的结果（记在发送记录里），通过 Status 返回：
// 当成报错的话页面只剩「系统内部错误」，操作人分不清短信发没发出。没交给服务商就被拒绝的仍返回报错。
func (s *Service) Send(ctx context.Context, input *model.SmsSendInput) (*model.SmsSendOutput, error) {
	output, err := s.SendForNotification(ctx, input, nil)
	if err != nil && output != nil && output.LogId != 0 {
		g.Log().Warningf(ctx, "后台手动发短信没有成功 log=%d status=%s", output.LogId, output.Status)
		return output, nil
	}
	return output, err
}

func (s *Service) SendForNotification(ctx context.Context, input *model.SmsSendInput, channel *model.NotificationChannelInput) (*model.SmsSendOutput, error) {
	// A caller-owned transaction would delay the sending intent commit until
	// after the provider call, and roll it back on an unknown delivery outcome.
	if gdb.TXFromCtx(ctx, g.DB().GetGroup()) != nil {
		return nil, gerror.New("SMS delivery cannot run inside a transaction")
	}
	requestID := strings.TrimSpace(input.RequestId)
	// 后台手动发送（channel 为空）只接受手动请求标识；通知投递传入渠道配置，使用 sys: 开头的系统请求标识。
	if channel == nil {
		if err := ValidateSmsRequestID(requestID); err != nil {
			return nil, err
		}
	} else if !smsSystemRequestIDPattern.MatchString(requestID) {
		return nil, smsInputError("sms.request_id_invalid")
	}
	phone := strings.TrimSpace(input.Phone)
	if err := phonevalidation.ValidateOptionalPhone(phone); err != nil {
		return nil, err
	}
	if phone == "" {
		return nil, smsInputError("sms.phone_required")
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	prepared := SmsPreparedSend{LogID: snowflake.GenID(), RequestID: requestID, Variables: copyStringMap(input.Variables)}
	err := tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		phoneHash, err := HashSMSPhone(ctx, phone)
		if err != nil {
			return err
		}
		useExisting := func(existing *entity.SmsSendLog) error {
			// 只复用自己的请求：别人用过的请求标识一律拒绝，不比对号码，否则重放别人的标识、换一个猜测的号码，
			// 就能从“复用成功”和“被拒”判断该号码是否收过短信。系统发送（通知、会员）的操作人都是 0。
			if existing.CreatedBy != bizctx.UserID(ctx) ||
				!smsSendPayloadMatches(existing, input.TemplateId, phoneHash, prepared.Variables) {
				return smsInputError("sms.request_id_used")
			}
			if existing.Status == "sending" && existing.CreatedAt != nil &&
				existing.CreatedAt.Before(gtime.New(time.Now().Add(-SmsSendingRecoveryAge))) {
				result, updateErr := dao.SmsSendLog.Ctx(ctx).TX(tx).
					Where(do.SmsSendLog{Id: existing.Id, TenantId: tenantID, RequestId: requestID, Status: "sending"}).
					Data(do.SmsSendLog{Status: "unknown", Error: "sms.send_result_timeout_unconfirmed", TextParams: i18n.ParamsJSON(nil), FinishedAt: gtime.Now()}).Update()
				if updateErr != nil {
					return updateErr
				}
				if updateErr = pgmodel.RequireSingleRow(result, "sms.send_status_changed"); updateErr != nil {
					return updateErr
				}
				existing.Status = "unknown"
			}
			prepared.LogID, prepared.Status, prepared.SkipProvider = existing.Id, existing.Status, true
			return nil
		}

		var existing entity.SmsSendLog
		if err = dao.SmsSendLog.Ctx(ctx).TX(tx).
			Where(do.SmsSendLog{TenantId: tenantID, RequestId: requestID}).LockUpdate().Scan(&existing); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if existing.Id != 0 {
			return useExisting(&existing)
		}

		var template entity.SmsTemplate
		if err = dao.SmsTemplate.Ctx(ctx).TX(tx).Where(do.SmsTemplate{Id: input.TemplateId, TenantId: tenantID, Status: consts.StatusEnabled}).Scan(&template); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if template.Id == 0 {
			return smsInputError("sms.template_unavailable")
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
				return smsInputError("sms.channel_not_enabled")
			}
			if err := notificationchannel.ValidateNotificationChannel(config); err != nil {
				return err
			}
			channel = &config
		}
		// 服务商要求的模板编号、签名和号码格式在写发送记录前检查，不满足时明确失败、不调用服务商。
		if err := smsprovider.ValidateSend(channel.Provider, template.ProviderTemplateId, template.Signature, phone); err != nil {
			return err
		}
		prepared.Provider = channel.Provider
		prepared.TemplateCode, prepared.ProviderTemplateID = template.Code, template.ProviderTemplateId
		prepared.Signature, prepared.Content = template.Signature, rendered
		prepared.VariableOrder = SmsTemplateVariablesInOrder(template.Content)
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
			Where(do.SmsSendLog{TenantId: tenantID, RequestId: requestID}).LockUpdate().Scan(&existing); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if existing.Id == 0 {
			return smsInputError("sms.send_conflict")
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

	messageID, sendErr := sendSMSToProvider(ctx, prepared, phone, *channel, smsProviderTimeout)
	status := "sent"
	if sendErr != nil {
		status = "failed"
		if smsprovider.DeliveryOutcomeUnknown(sendErr) {
			status = "unknown"
		}
	}
	publicError := SmsPublicMessage(sendErr)
	// Persist the outcome even if the client disconnects while the gateway is
	// responding. Keep tracing/tenant values, but bound this independent cleanup.
	finishCtx, cancelFinish := context.WithTimeout(context.WithoutCancel(ctx), resultWriteTimeout)
	defer cancelFinish()
	finishErr := tenancy.WithTenantContext(finishCtx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		data := do.SmsSendLog{Status: status, ProviderMessageId: messageID, Error: publicError.Key, TextParams: i18n.ParamsJSON(publicError.Params), FinishedAt: gtime.Now()}
		if status == "sent" {
			data.SentAt = gtime.Now()
		}
		result, err := dao.SmsSendLog.Ctx(ctx).TX(tx).
			Where(do.SmsSendLog{Id: prepared.LogID, TenantId: tenantID, RequestId: requestID, Status: "sending"}).
			Data(data).Update()
		if err != nil {
			return err
		}
		if err := pgmodel.RequireSingleRow(result, "sms.send_status_changed"); err != nil {
			return err
		}
		logforward.MarkNew(ctx, tenantID, logforward.SMS)
		return nil
	})
	if finishErr != nil {
		return nil, finishErr
	}
	if sendErr != nil {
		output := &model.SmsSendOutput{LogId: prepared.LogID, Status: status, Reason: publicError, Temporary: smsprovider.DeliveryTemporary(sendErr)}
		if status == "unknown" {
			return output, inputerror.New(gcode.CodeInternalError.Code(), "sms.send_result_unknown")
		}
		return output, inputerror.New(gcode.CodeInternalError.Code(), "sms.send_failed")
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
			return smsInputError("sms.too_frequent")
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

func (s *Service) LogList(ctx context.Context, input *model.SmsLogListInput) (*model.SmsLogListOutput, error) {
	// 页面列表：总数先数到上限，真实总数由页面再请求一次。
	ctx = pgmodel.WithCappedListTotal(ctx)
	createdRange, err := listfilter.ParseListCreatedRange(input.CreatedFrom, input.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantID := bizctx.TenantIDOrDefault(ctx)
	output := &model.SmsLogListOutput{Items: []model.SmsLogItem{}}
	err = tenancy.WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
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
		total, totalCapped, err := pgmodel.ListTotal(ctx, query)
		if err != nil {
			return err
		}
		output.Total, output.TotalCapped = total, totalCapped
		var rows []entity.SmsSendLog
		page, err := pgmodel.LargePage(query, "id", listfilter.Order(ctx, "smsLog", "", "created_at DESC, id DESC"), pgmodel.ListPage{Page: input.Page, Size: input.PageSize, Total: total, TotalCapped: totalCapped})
		if err != nil {
			return err
		}
		if err = page.Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			output.Items = append(output.Items, model.SmsLogItem{Id: row.Id, RequestId: row.RequestId, TemplateId: row.TemplateId,
				TemplateCode: row.TemplateCode, PhoneMasked: row.PhoneMasked, TemplateSnapshot: row.TemplateSnapshot,
				Variables: smsVariablesFromJSON(row.Variables), Provider: row.Provider, ProviderMessageId: row.ProviderMessageId,
				Status: row.Status, Error: smsLogErrorText(ctx, row), SentAt: viewtime.Format(row.SentAt), CreatedAt: viewtime.Format(row.CreatedAt)})
		}
		return nil
	})
	return output, err
}

// smsLogErrorText 按查看人的语言渲染发送记录的报错：error 列存编码，text_params 列存参数。
func smsLogErrorText(ctx context.Context, row entity.SmsSendLog) string {
	if row.Error == "" {
		return ""
	}
	params := ""
	if row.TextParams != nil {
		params = row.TextParams.MustToJsonString()
	}
	return i18n.Stored(ctx, row.Error, params)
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

func MaskSMSPhone(phone string) string {
	runes := []rune(smsprovider.NormalizePhone(phone))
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

// smsPhoneHashPurpose 是短信发送记录手机号指纹（sms_send_log.phone_hash）的签名用途。
const smsPhoneHashPurpose = "sms.phone_hash"

// HashSMSPhone 返回手机号的指纹（十六进制 HMAC-SHA256）：按号码查发送记录、统计发送额度用，不存号码原文。
// 只保留数字和加号后计算，同一号码的不同写法得到同一个值。没有配置加密主密钥时返回 envelope.ErrMasterKeyMissing。
func HashSMSPhone(ctx context.Context, phone string) (string, error) {
	return envelope.MAC(ctx, smsPhoneHashPurpose, canonicalSMSPhone(phone))
}

// mainlandMobilePattern 是不带国家码的中国大陆手机号：1 开头、11 位。
var mainlandMobilePattern = regexp.MustCompile(`^1[0-9]{10}$`)

// canonicalSMSPhone 把同一个号码的不同写法归成一种再算指纹：0086 开头换成 +86，不带国家码的大陆手机号补上 +86。
// 不归一的话 138…、+86138…、0086138… 是三个指纹，按号码统计的手动发送额度能换写法绕过，清除会员数据时也会漏掉别的写法。
func canonicalSMSPhone(phone string) string {
	normalized := smsprovider.NormalizePhone(phone)
	switch {
	case strings.HasPrefix(normalized, "00"):
		return "+" + strings.TrimPrefix(normalized, "00")
	case mainlandMobilePattern.MatchString(normalized):
		return "+86" + normalized
	}
	return normalized
}
