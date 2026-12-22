package channel

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/notification"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

func ValidateNotificationChannel(in model.NotificationChannelInput) error {
	if in.Status != 1 && in.Status != 2 {
		return inputerror.Invalid("notification.channel_status_invalid")
	}
	switch in.Channel {
	case "email":
		if in.Host == "" || strings.ContainsAny(in.Host, "/\r\n\t ") || in.Port < 1 || in.Port > 65535 || (in.TLSMode != "tls" && in.TLSMode != "starttls") {
			return inputerror.Invalid("notification.smtp_server_invalid")
		}
		if err := notification.ValidateReceiver("email", in.From); err != nil {
			return inputerror.Invalid("notification.smtp_from_invalid")
		}
		if strings.ContainsAny(in.Username, "\r\n") {
			return inputerror.Invalid("notification.smtp_username_invalid")
		}
	case "sms":
		if err := validateSMSChannel(in); err != nil {
			return err
		}
	case "telegram", "lark", "wecom", "dingtalk", "webhook":
		if strings.TrimSpace(in.TargetName) == "" {
			return inputerror.Invalid("notification.target_name_required")
		}
		if err := notification.ValidateBotConfig(NotificationBotConfig(in)); err != nil {
			return err
		}
	default:
		return inputerror.Invalid("notification.channel_unsupported")
	}
	return nil
}

func NotificationBotConfig(in model.NotificationChannelInput) notification.BotConfig {
	return notification.BotConfig{Channel: in.Channel, Endpoint: in.Endpoint, Token: in.Token, Secret: in.Secret, ChatID: in.ChatID}
}

// NotificationChannelPurpose 是通知渠道配置密文（notification_channel.settings）绑定的用途，对象编号是渠道编号。
const NotificationChannelPurpose = "notification_channel.settings"

// NotificationPayloadPurpose 是通知投递载荷密文（notification_delivery.payload）绑定的用途，对象编号是投递编号。
const NotificationPayloadPurpose = "notification_delivery.payload"

func init() {
	envelope.RegisterField(envelope.Field{Table: "shared.notification_channel", Column: "settings", JSON: true})
	envelope.RegisterField(envelope.Field{Table: "shared.notification_delivery", Column: "payload", JSON: true})
}

func NotificationChannelTx(ctx context.Context, tx gdb.TX, tenant, channel string) (entity.NotificationChannel, model.NotificationChannelInput, error) {
	var row entity.NotificationChannel
	var config model.NotificationChannelInput
	err := dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: tenant, Channel: channel}).Fields("id,channel,status,settings").Scan(&row)
	if err != nil && !pgmodel.IsNoRows(err) {
		return row, config, err
	}
	if row.Id == 0 {
		return row, config, nil
	}
	plain, err := envelope.DecryptJSONObject(ctx, tenant, row.Id, NotificationChannelPurpose, row.Settings.Map())
	if err != nil {
		return row, config, err
	}
	err = gconv.Scan(plain, &config)
	config.Channel = row.Channel
	config.Status = row.Status
	return row, config, err
}
