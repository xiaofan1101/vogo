package logforward

import (
	"context"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gctx"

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
	smsservice "vogo/internal/service/sms"
	phonevalidation "vogo/utility/phone"
)

// 平台目标外发租户日志的通知：站内信之外，再用平台通知中心的邮件、短信渠道发给同一批租户管理员，只发给这次第一次收到
// 站内信的人，重试不重复发。平台渠道没配置或停用、短信模板没启用、管理员没有邮箱或手机号、管理员关了「系统消息」时跳过并记日志；
// 发送失败只记日志，不影响站内信。做法与租户到期提醒相同（service/tenant/tenant_expiry_reminder.go）。日志只记用户 ID。
const (
	// NoticeSmsTemplateCode 是初始化 SQL 里平台的「日志外发变更通知」短信模板编码。
	NoticeSmsTemplateCode = "log_forward_notice"
	// noticeSmsRequestKind 是这类短信的系统请求标识：sys:logforward:<目标>:<设置版本>:<事件>:<用户>，同一事件同一人只发一条。
	noticeSmsRequestKind = "logforward"
)

// noticeEventCodes 是短信请求标识里事件的编号（请求标识只能放数字）。
var noticeEventCodes = map[string]int64{"started": 1, "disabled": 2, "deleted": 3}

// noticeContact 是收通知的租户管理员。
type noticeContact struct {
	Id          int64       `json:"id"`
	Email       string      `json:"email"`
	Phone       string      `json:"phone"`
	Preferences *gjson.Json `json:"notification_preferences"`
}

// wantsSystemMessage 读个人中心「系统消息」开关；没设置时按开启，与个人中心的默认值一致。
func (c noticeContact) wantsSystemMessage() bool {
	if c.Preferences == nil {
		return true
	}
	value := c.Preferences.Get("systemMessage")
	if value == nil || value.IsNil() {
		return true
	}
	return value.Bool()
}

// noticeOutboundChannels 是平台可用的站外渠道；nil 表示没配置或没启用。
type noticeOutboundChannels struct {
	Email         *model.NotificationChannelInput
	SMS           *model.NotificationChannelInput
	SMSTemplateId int64
}

// 渠道读取和发送用变量保存，测试换成假渠道、假发送。
var (
	loadNoticeChannels = loadPlatformNoticeChannels
	sendNoticeEmail    = func(ctx context.Context, config notification.SMTPConfig, receiver, subject, content string) error {
		return notification.SendEmailWithConfig(ctx, config, receiver, subject, content)
	}
	sendNoticeSMS = func(ctx context.Context, input *model.SmsSendInput, channel *model.NotificationChannelInput) (*model.SmsSendOutput, error) {
		return smsSvc.SendForNotification(ctx, input, channel)
	}
	smsSvc = smsservice.New()
)

func tenantNameTx(ctx context.Context, tx gdb.TX, tenantID string) (string, error) {
	value, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Unscoped().Where(do.Tenant{Id: tenantID}).Value(dao.Tenant.Columns().Name)
	if err != nil {
		return "", err
	}
	return value.String(), nil
}

func noticeContactsTx(ctx context.Context, tx gdb.TX, tenantID string, userIDs []int64) ([]noticeContact, error) {
	var contacts []noticeContact
	err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("id, email, phone, notification_preferences").
		Where(do.AdminUser{TenantId: tenantID}).WhereIn("id", userIDs).OrderAsc("id").Scan(&contacts)
	if err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	return contacts, nil
}

// loadPlatformNoticeChannels 在独立的平台事务里读平台的邮件、短信渠道和这类通知的短信模板。
func loadPlatformNoticeChannels(ctx context.Context) (noticeOutboundChannels, error) {
	var result noticeOutboundChannels
	err := tenancy.WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		_, email, err := notificationchannel.NotificationChannelTx(ctx, tx, consts.DefaultTenantId, "email")
		if err != nil {
			return err
		}
		if noticeChannelUsable(email) {
			result.Email = &email
		}
		_, sms, err := notificationchannel.NotificationChannelTx(ctx, tx, consts.DefaultTenantId, "sms")
		if err != nil || !noticeChannelUsable(sms) {
			return err
		}
		var template entity.SmsTemplate
		if err := dao.SmsTemplate.Ctx(ctx).TX(tx).Fields("id").
			Where(do.SmsTemplate{TenantId: consts.DefaultTenantId, Code: NoticeSmsTemplateCode, Status: consts.StatusEnabled}).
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

func noticeChannelUsable(config model.NotificationChannelInput) bool {
	return config.Status == consts.StatusEnabled && notificationchannel.ValidateNotificationChannel(config) == nil
}

// noticeOutboundQueueSize 是排队等发的站外通知（一个租户一次事件一条）上限。满了不等，跳过这一条的邮件短信并记日志，
// 站内信已经写好。
const noticeOutboundQueueSize = 256

// noticeOutboundJob 是一条待发的站外通知：一个租户的一次事件，发给其中第一次收到站内信的管理员。
type noticeOutboundJob struct {
	target     entity.LogForwardTarget
	tenantID   string
	tenantName string
	event      string
	contacts   []noticeContact
}

var (
	noticeOutboundQueue = make(chan noticeOutboundJob, noticeOutboundQueueSize)
	noticeOutboundStart sync.Once
	// noticeOutboundPending 是已排队、还没发完的条数，测试用它等队列发完。
	noticeOutboundPending sync.WaitGroup
)

// queueNoticeOutbound 把站外通知交给本节点的发送协程，不等发送：邮件单次最长 10 秒、短信要请求网关，在推送程序里
// 逐个发会拖住所有外发、让推送租约过期；在请求里发会让停用、删除目标的请求等所有租户的邮件短信发完。
// 发送协程一条一条发，不会一下子并发几百封。站外通知只尽力发送（失败只记日志），进程退出时还没发的不补发。
func queueNoticeOutbound(ctx context.Context, job noticeOutboundJob) {
	noticeOutboundStart.Do(func() { go runNoticeOutbound() })
	noticeOutboundPending.Add(1)
	select {
	case noticeOutboundQueue <- job:
	default:
		noticeOutboundPending.Done()
		g.Log().Warningf(withoutForward(ctx), "日志外发通知: 待发的邮件短信太多，这一条只发站内信 tenant=%s target=%d event=%s", job.tenantID, job.target.Id, job.event)
	}
}

func runNoticeOutbound() {
	for job := range noticeOutboundQueue {
		dispatchNoticeOutbound(gctx.New(), job.target, job.tenantID, job.tenantName, job.event, job.contacts)
		noticeOutboundPending.Done()
	}
}

// dispatchNoticeOutbound 给第一次收到站内信的管理员发邮件和短信。在事务提交之后调用：短信服务不在事务里发送。
// 邮件和短信发到系统外、收件人的语言无从得知，按默认语言渲染。
func dispatchNoticeOutbound(ctx context.Context, target entity.LogForwardTarget, tenantID, tenantName, event string, contacts []noticeContact) {
	ctx = bizctx.WithValues(withoutForward(ctx), bizctx.Values{TenantID: consts.DefaultTenantId})
	channels, err := loadNoticeChannels(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "日志外发通知: 读取平台邮件、短信渠道失败，只发站内信 tenant=%s target=%d error=%s", tenantID, target.Id, safelog.DiagnosticError(err))
		return
	}
	if channels.Email == nil && channels.SMS == nil {
		g.Log().Infof(ctx, "日志外发通知: 平台邮件、短信渠道或短信模板 %s 未配置或未启用，只发站内信 tenant=%s target=%d", NoticeSmsTemplateCode, tenantID, target.Id)
		return
	}
	text := noticeText(target, event)
	subject := i18n.Text(i18n.Default, text.TitleKey, text.Params)
	body := i18n.Text(i18n.Default, text.ContentKey, text.Params)
	variables := map[string]string{"tenant_name": tenantName, "event": i18n.Text(i18n.Default, "logforward.events."+event, nil)}
	for _, contact := range contacts {
		if !contact.wantsSystemMessage() {
			g.Log().Infof(ctx, "日志外发通知: 用户关闭了系统消息，只发站内信 tenant=%s user=%d", tenantID, contact.Id)
			continue
		}
		if channels.Email != nil {
			sendNoticeEmailTo(ctx, tenantID, *channels.Email, subject, body, contact)
		}
		if channels.SMS != nil {
			input := &model.SmsSendInput{
				TemplateId: channels.SMSTemplateId,
				RequestId:  smsservice.SystemSmsRequestID(noticeSmsRequestKind, target.Id, int64(target.Revision), noticeEventCodes[event], contact.Id),
				Variables:  variables,
			}
			sendNoticeSMSTo(ctx, tenantID, *channels.SMS, input, contact)
		}
	}
}

func sendNoticeEmailTo(ctx context.Context, tenantID string, channel model.NotificationChannelInput, subject, body string, contact noticeContact) {
	receiver := strings.TrimSpace(contact.Email)
	if receiver == "" || notification.ValidateReceiver("email", receiver) != nil {
		g.Log().Infof(ctx, "日志外发通知: 用户没有可用的邮箱，跳过邮件 tenant=%s user=%d", tenantID, contact.Id)
		return
	}
	config := notification.SMTPConfig{Host: channel.Host, Port: channel.Port, Username: channel.Username, Password: channel.Password, From: channel.From, TLSMode: channel.TLSMode}
	if err := sendNoticeEmail(ctx, config, receiver, subject, body); err != nil {
		g.Log().Warningf(ctx, "日志外发通知: 邮件发送失败 tenant=%s user=%d error=%s", tenantID, contact.Id, safelog.DiagnosticError(err))
	}
}

func sendNoticeSMSTo(ctx context.Context, tenantID string, channel model.NotificationChannelInput, input *model.SmsSendInput, contact noticeContact) {
	phone := strings.TrimSpace(contact.Phone)
	if phone == "" || phonevalidation.ValidateOptionalPhone(phone) != nil {
		g.Log().Infof(ctx, "日志外发通知: 用户没有可用的手机号，跳过短信 tenant=%s user=%d", tenantID, contact.Id)
		return
	}
	message := *input
	message.Phone = phone
	if _, err := sendNoticeSMS(ctx, &message, &channel); err != nil {
		g.Log().Warningf(ctx, "日志外发通知: 短信发送失败 tenant=%s user=%d error=%s", tenantID, contact.Id, safelog.DiagnosticError(err))
	}
}
