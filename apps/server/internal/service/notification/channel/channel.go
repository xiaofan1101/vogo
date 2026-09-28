package channel

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/notification"
	"vogo/internal/security/jobpayload"
)

func ValidateNotificationChannel(in model.NotificationChannelInput) error {
	if in.Status != 1 && in.Status != 2 {
		return inputerror.Invalid("渠道状态无效")
	}
	switch in.Channel {
	case "email":
		if in.Host == "" || strings.ContainsAny(in.Host, "/\r\n\t ") || in.Port < 1 || in.Port > 65535 || (in.TLSMode != "tls" && in.TLSMode != "starttls") {
			return inputerror.Invalid("请填写有效的 SMTP 主机、端口与 TLS 模式")
		}
		if err := notification.ValidateReceiver("email", in.From); err != nil {
			return inputerror.Invalid("发件邮箱无效")
		}
		if strings.ContainsAny(in.Username, "\r\n") {
			return inputerror.Invalid("SMTP 用户名无效")
		}
	case "sms":
		if err := notification.ValidateHTTPSAddress(in.Endpoint); err != nil {
			return inputerror.Invalid(err.Error())
		}
	case "telegram", "lark", "wecom", "dingtalk", "webhook":
		if strings.TrimSpace(in.TargetName) == "" {
			return inputerror.Invalid("请填写共享接收目标名称")
		}
		if err := notification.ValidateBotConfig(NotificationBotConfig(in)); err != nil {
			return inputerror.Invalid(err.Error())
		}
	default:
		return inputerror.Invalid("不支持的通知渠道")
	}
	return nil
}

func NotificationBotConfig(in model.NotificationChannelInput) notification.BotConfig {
	return notification.BotConfig{Channel: in.Channel, Endpoint: in.Endpoint, Token: in.Token, Secret: in.Secret, ChatID: in.ChatID}
}

const NotificationChannelPurpose = "notification_channel.settings"

const NotificationPayloadPurpose = "notification_delivery.payload"

func NotificationChannelTx(ctx context.Context, tx gdb.TX, tenant, channel string) (entity.NotificationChannel, model.NotificationChannelInput, error) {
	var row entity.NotificationChannel
	var config model.NotificationChannelInput
	err := dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: tenant, Channel: channel}).Fields("id,channel,status,settings").Scan(&row)
	if err != nil && !dbmodel.IsNoRows(err) {
		return row, config, err
	}
	if row.Id == 0 {
		return row, config, nil
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return row, config, err
	}
	plain, _, err := jobpayload.DecryptJSONObject(key, tenant, row.Id, NotificationChannelPurpose, row.Settings.Map())
	if err != nil {
		return row, config, err
	}
	err = gconv.Scan(plain, &config)
	config.Channel = row.Channel
	config.Status = row.Status
	return row, config, err
}
