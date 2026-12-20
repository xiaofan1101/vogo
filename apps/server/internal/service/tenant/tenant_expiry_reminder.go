package tenant

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/notification"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	notificationchannel "vogo/internal/service/notification/channel"
	"vogo/internal/service/notification/inbox"
	smsservice "vogo/internal/service/sms"
	phonevalidation "vogo/utility/phone"
)

// 到期提醒的邮件和短信：站内信第一次写入后（重复事件不再发送），用平台通知中心的邮件、短信渠道给同一批管理员各发一次。
// 平台渠道未配置或停用、短信模板未启用、管理员没有邮箱或手机号、管理员关闭了「系统消息」偏好时跳过并记日志；
// 发送失败只记日志，不影响已经写入的站内信，也不影响其他租户。日志只记用户 ID，不记邮箱和手机号。
const (
	// TenantExpirySmsTemplateCode 是初始化 SQL 里平台的「租户到期提醒」短信模板编码。
	TenantExpirySmsTemplateCode = "tenant_expiry_reminder"
	// tenantExpirySmsRequestKind 是到期提醒短信的系统请求标识类型：sys:tenantexpiry:<到期时间戳>:<用户ID>，
	// 同一到期时间、同一用户只发一条，重试复用同一条发送记录。
	tenantExpirySmsRequestKind = "tenantexpiry"
)

// expiryReminderContact 是到期提醒接收人：站内信按 ID 写入，邮件和短信用邮箱、手机号。
type expiryReminderContact struct {
	Id          int64       `json:"id"`
	Email       string      `json:"email"`
	Phone       string      `json:"phone"`
	Preferences *gjson.Json `json:"notification_preferences"`
}

// wantsSystemMessage 读取个人中心「系统消息」开关；没有设置时按开启处理，与个人中心的默认值一致。
func (c expiryReminderContact) wantsSystemMessage() bool {
	if c.Preferences == nil {
		return true
	}
	value := c.Preferences.Get("systemMessage")
	if value == nil || value.IsNil() {
		return true
	}
	return value.Bool()
}

// expiryReminderMessage 是一次到期提醒的内容，站内信、邮件、短信使用同一份。站内信存编码，读出时按查看人的语言渲染；
// 邮件发出后不能再改，收件人的界面语言也无从得知（后台任务、账号没有语言偏好），按默认语言渲染。
type expiryReminderMessage struct {
	TenantName string
	ExpireAt   time.Time
	ExpireText string
	Notice     inbox.SystemText
}

// emailSubject、emailBody 是邮件的标题和正文，按默认语言渲染。
func (m expiryReminderMessage) emailSubject() string {
	return i18n.Text(i18n.Default, m.Notice.TitleKey, m.Notice.Params)
}

func (m expiryReminderMessage) emailBody() string {
	return i18n.Text(i18n.Default, m.Notice.ContentKey, m.Notice.Params)
}

// expiryReminderChannels 是平台可用的站外渠道；nil 表示未配置或未启用，跳过该渠道。
type expiryReminderChannels struct {
	Email         *model.NotificationChannelInput
	SMS           *model.NotificationChannelInput
	SMSTemplateId int64
}

// 渠道读取和发送函数用变量保存，测试可以替换为假渠道、假发送，验证只发一次和偏好处理。
var (
	expiryReminderChannelLoader = loadExpiryReminderChannels
	sendExpiryReminderEmail     = func(ctx context.Context, config notification.SMTPConfig, receiver, subject, content string) error {
		return notification.SendEmailWithConfig(ctx, config, receiver, subject, content)
	}
	sendExpiryReminderSMS = func(ctx context.Context, input *model.SmsSendInput, channel *model.NotificationChannelInput) (*model.SmsSendOutput, error) {
		return smsSvc.SendForNotification(ctx, input, channel)
	}
)

// loadExpiryReminderChannels 在独立的平台事务中读取平台的邮件、短信渠道和到期提醒短信模板。
func loadExpiryReminderChannels(ctx context.Context) (expiryReminderChannels, error) {
	var result expiryReminderChannels
	err := tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		_, email, err := notificationchannel.NotificationChannelTx(ctx, tx, consts.DefaultTenantId, "email")
		if err != nil {
			return err
		}
		if expiryReminderChannelUsable(email) {
			result.Email = &email
		}
		_, sms, err := notificationchannel.NotificationChannelTx(ctx, tx, consts.DefaultTenantId, "sms")
		if err != nil {
			return err
		}
		if !expiryReminderChannelUsable(sms) {
			return nil
		}
		var template entity.SmsTemplate
		if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Fields("id").
			Where(do.SmsTemplate{TenantId: consts.DefaultTenantId, Code: TenantExpirySmsTemplateCode, Status: consts.StatusEnabled}).
			Scan(&template); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if template.Id > 0 {
			result.SMS, result.SMSTemplateId = &sms, template.Id
		}
		return nil
	})
	return result, err
}

func expiryReminderChannelUsable(config model.NotificationChannelInput) bool {
	return config.Status == consts.StatusEnabled && notificationchannel.ValidateNotificationChannel(config) == nil
}

// dispatchExpiryReminder 给第一次收到站内信的管理员发邮件和短信。必须在租户事务提交之后调用：
// 短信服务不允许在事务内发送，站内信回滚时也不能已经发出邮件。
func dispatchExpiryReminder(ctx context.Context, tenantId string, message expiryReminderMessage, contacts []expiryReminderContact) {
	if len(contacts) == 0 {
		return
	}
	// 邮件和短信由平台发出，发送记录写在平台租户下。
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId})
	channels, err := expiryReminderChannelLoader(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "租户到期提醒: 读取平台邮件、短信渠道失败，只发站内信 tenant=%s error=%s", tenantId, safelog.DiagnosticError(err))
		return
	}
	if channels.Email == nil {
		g.Log().Infof(ctx, "租户到期提醒: 平台邮件渠道未配置或未启用，跳过邮件 tenant=%s", tenantId)
	}
	if channels.SMS == nil {
		g.Log().Infof(ctx, "租户到期提醒: 平台短信渠道或模板 %s 未配置或未启用，跳过短信 tenant=%s", TenantExpirySmsTemplateCode, tenantId)
	}
	if channels.Email == nil && channels.SMS == nil {
		return
	}
	for _, contact := range contacts {
		if !contact.wantsSystemMessage() {
			g.Log().Infof(ctx, "租户到期提醒: 用户关闭了系统消息，只发站内信 tenant=%s user=%d", tenantId, contact.Id)
			continue
		}
		if channels.Email != nil {
			sendExpiryReminderEmailTo(ctx, tenantId, *channels.Email, message, contact)
		}
		if channels.SMS != nil {
			sendExpiryReminderSMSTo(ctx, tenantId, *channels.SMS, channels.SMSTemplateId, message, contact)
		}
	}
}

func sendExpiryReminderEmailTo(ctx context.Context, tenantId string, channel model.NotificationChannelInput, message expiryReminderMessage, contact expiryReminderContact) {
	receiver := strings.TrimSpace(contact.Email)
	if receiver == "" {
		g.Log().Infof(ctx, "租户到期提醒: 用户没有邮箱，跳过邮件 tenant=%s user=%d", tenantId, contact.Id)
		return
	}
	if notification.ValidateReceiver("email", receiver) != nil {
		g.Log().Warningf(ctx, "租户到期提醒: 用户邮箱格式无效，跳过邮件 tenant=%s user=%d", tenantId, contact.Id)
		return
	}
	config := notification.SMTPConfig{Host: channel.Host, Port: channel.Port, Username: channel.Username, Password: channel.Password, From: channel.From, TLSMode: channel.TLSMode}
	if err := sendExpiryReminderEmail(ctx, config, receiver, message.emailSubject(), message.emailBody()); err != nil {
		g.Log().Warningf(ctx, "租户到期提醒: 邮件发送失败 tenant=%s user=%d error=%s", tenantId, contact.Id, safelog.DiagnosticError(err))
	}
}

func sendExpiryReminderSMSTo(ctx context.Context, tenantId string, channel model.NotificationChannelInput, templateId int64, message expiryReminderMessage, contact expiryReminderContact) {
	phone := strings.TrimSpace(contact.Phone)
	if phone == "" {
		g.Log().Infof(ctx, "租户到期提醒: 用户没有手机号，跳过短信 tenant=%s user=%d", tenantId, contact.Id)
		return
	}
	if phonevalidation.ValidateOptionalPhone(phone) != nil {
		g.Log().Warningf(ctx, "租户到期提醒: 用户手机号格式无效，跳过短信 tenant=%s user=%d", tenantId, contact.Id)
		return
	}
	input := &model.SmsSendInput{
		TemplateId: templateId,
		RequestId:  smsservice.SystemSmsRequestID(tenantExpirySmsRequestKind, message.ExpireAt.Unix(), contact.Id),
		Phone:      phone,
		Variables:  map[string]string{"tenant_name": message.TenantName, "expire_date": message.ExpireText},
	}
	result, err := sendExpiryReminderSMS(ctx, input, &channel)
	if err != nil {
		g.Log().Warningf(ctx, "租户到期提醒: 短信发送失败 tenant=%s user=%d error=%s", tenantId, contact.Id, safelog.DiagnosticError(err))
		return
	}
	if result != nil && result.Status != "sent" {
		g.Log().Warningf(ctx, "租户到期提醒: 短信发送结果为 %s，请在短信发送记录中核对 tenant=%s user=%d", result.Status, tenantId, contact.Id)
	}
}

var smsSvc = smsservice.New()
