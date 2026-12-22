package notification

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/envelope"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	notificationchannel "vogo/internal/service/notification/channel"
	smsservice "vogo/internal/service/sms"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/snowflake"
)

type NotificationCenterService struct{}

func NewNotificationCenterService() *NotificationCenterService { return &NotificationCenterService{} }

func requireNotificationPermission(ctx context.Context, code string) error {
	ok, err := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), []string{code})
	if err != nil {
		return err
	}
	if !ok {
		return inputerror.New(consts.CodeNoPermission, "notification.permission_denied")
	}
	return nil
}

func (s *NotificationCenterService) Channels(ctx context.Context) ([]model.NotificationChannelItem, error) {
	if err := requireNotificationPermission(ctx, "notification:channel:list"); err != nil {
		return nil, err
	}
	result := []model.NotificationChannelItem{{Channel: "inbox", Status: 1}}
	err := tenancy.WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		for _, channel := range externalNotificationChannels {
			if isBotChannel(channel) {
				row, config, err := botChannelTx(ctx, tx, bizctx.TenantIDOrDefault(ctx), channel)
				if err != nil {
					return err
				}
				item := model.NotificationChannelItem{Id: row.Id, Channel: channel, Status: consts.StatusDisabled}
				if row.Id != 0 {
					item.Status = row.Status
				}
				config.Platform = channel
				view := botplatform.Public(config)
				item.Bot = &view
				result = append(result, item)
				continue
			}
			row, config, err := notificationchannel.NotificationChannelTx(ctx, tx, bizctx.TenantIDOrDefault(ctx), channel)
			if err != nil {
				return err
			}
			item := model.NotificationChannelItem{Channel: channel, Status: 2, Port: 587, TLSMode: "starttls"}
			if row.Id != 0 {
				item.Status = config.Status
				item.Host = config.Host
				item.Port = config.Port
				item.Username = config.Username
				item.From = config.From
				item.TLSMode = config.TLSMode
				// Bot URLs contain credentials. All gateway URLs are write-only, too.
				item.HasEndpoint = config.Endpoint != ""
				item.TargetName = config.TargetName
				item.HasSigningSecret = config.Secret != ""
				item.HasSecret = config.Password != "" || config.Token != "" || config.AccessKeySecret != ""
				item.Provider = config.Provider
				item.AccessKeyId = config.AccessKeyId
				item.ApiHost = config.ApiHost
				item.SdkAppId = config.SdkAppId
				item.Region = config.Region
			}
			result = append(result, item)
		}
		return nil
	})
	return result, err
}
func (s *NotificationCenterService) UpdateChannel(ctx context.Context, input model.NotificationChannelInput) error {
	if err := requireNotificationPermission(ctx, "notification:channel:manage"); err != nil {
		return err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		// Tenant row serializes channel creation and configuration changes.
		if err := lockNotificationTenantTx(ctx, tx, tenant); err != nil {
			return err
		}
		row, previous, err := notificationchannel.NotificationChannelTx(ctx, tx, tenant, input.Channel)
		if err != nil {
			return err
		}
		id := row.Id
		if id == 0 {
			id = snowflake.GenID()
		}
		if input, err = completeNotificationChannelInput(input, previous); err != nil {
			return err
		}
		encrypted, err := envelope.EncryptJSONObject(ctx, tenant, id, notificationchannel.NotificationChannelPurpose, gconv.Map(input))
		if err != nil {
			return err
		}
		return saveChannelTx(ctx, tx, row.Id == 0, do.NotificationChannel{Id: id, TenantId: tenant, Channel: input.Channel, Status: input.Status, Settings: gjson.New(encrypted)})
	})
}

// saveChannelTx 新增或更新一个渠道的配置，调用方已锁住租户行。
func saveChannelTx(ctx context.Context, tx gdb.TX, create bool, data do.NotificationChannel) error {
	data.UpdatedBy = bizctx.UserID(ctx)
	if create {
		data.CreatedBy = data.UpdatedBy
		_, err := dao.NotificationChannel.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	}
	id := data.Id
	data.Id = nil
	return pgmodel.RequireOne(dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: data.TenantId, Id: id}).Data(data).Update())
}

func (s *NotificationCenterService) Templates(ctx context.Context, keyword string) ([]model.NotificationTemplateItem, error) {
	if err := requireNotificationPermission(ctx, "notification:send"); err != nil {
		return nil, err
	}
	items := make([]model.NotificationTemplateItem, 0)
	q := dao.SmsTemplate.Ctx(ctx).Where(do.SmsTemplate{TenantId: bizctx.TenantIDOrDefault(ctx), Status: 1}).Fields("id,name,content").Order("id").Limit(100)
	if keyword != "" {
		q = q.Where(fieldpolicy.KeywordSQL(ctx, "name ILIKE ?"), pgmodel.LikeContains(keyword))
	}
	if err := q.Scan(&items); err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Variables = smsservice.SmsTemplateVariables(items[i].Content)
	}
	return items, nil
}

func (s *NotificationCenterService) ChannelOptions(ctx context.Context) ([]model.NotificationChannelOption, error) {
	if err := requireNotificationPermission(ctx, "notification:send"); err != nil {
		return nil, err
	}
	result := []model.NotificationChannelOption{{Channel: "inbox", Status: 1}}
	err := tenancy.WithTenantContext(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		for _, channel := range externalNotificationChannels {
			if isBotChannel(channel) {
				option, err := botChannelOptionTx(ctx, tx, bizctx.TenantIDOrDefault(ctx), channel)
				if err != nil {
					return err
				}
				result = append(result, option)
				continue
			}
			row, config, err := notificationchannel.NotificationChannelTx(ctx, tx, bizctx.TenantIDOrDefault(ctx), channel)
			if err != nil {
				return err
			}
			status := 2
			if row.Id != 0 {
				status = row.Status
			}
			result = append(result, model.NotificationChannelOption{Channel: channel, Status: status, TargetName: config.TargetName})
		}
		return nil
	})
	return result, err
}

// completeNotificationChannelInput 整理表单内容、把留空的密钥补成已保存的值并校验，保存和发测试邮件用同一套规则。
func completeNotificationChannelInput(input, previous model.NotificationChannelInput) (model.NotificationChannelInput, error) {
	input.Host = strings.TrimSpace(input.Host)
	input.From = strings.TrimSpace(input.From)
	input.Endpoint = strings.TrimSpace(input.Endpoint)
	input, err := inheritNotificationChannelSecrets(notificationchannel.NormalizeSMSProviderFields(input), previous)
	if err != nil {
		return input, err
	}
	if err := notificationchannel.ValidateNotificationChannel(input); err != nil {
		return input, err
	}
	if input.Status == 1 && ((input.Channel == "email" && (input.Username == "") != (input.Password == "")) || (input.Channel == "sms" && !notificationchannel.SMSCredentialsComplete(input))) {
		return input, inputerror.Invalid("notification.channel_credentials_incomplete")
	}
	if strings.ContainsAny(input.Token, "\r\n") {
		return input, inputerror.Invalid("notification.gateway_token_invalid")
	}
	return input, nil
}

// inheritNotificationChannelSecrets 未填写的密钥沿用已保存的值；改了发送地址或邮件服务器后必须重新填写，
// 否则不知道密钥的管理员可以把它发往自己的服务器。换了短信服务商时旧服务商的凭据一律不沿用；
// 云短信改了 AccessKey ID（SecretId）或接入地址后也要重新填写密钥。
func inheritNotificationChannelSecrets(input, previous model.NotificationChannelInput) (model.NotificationChannelInput, error) {
	if input.Channel == "sms" && input.Provider != previous.Provider {
		return input, nil
	}
	if input.AccessKeySecret == "" && previous.AccessKeySecret != "" {
		if input.AccessKeyId != previous.AccessKeyId || input.ApiHost != previous.ApiHost {
			return input, inputerror.Invalid("notification.sms_secret_reenter")
		}
		input.AccessKeySecret = previous.AccessKeySecret
	}
	endpointChanged := input.Endpoint != "" && input.Endpoint != previous.Endpoint
	if input.Endpoint == "" {
		input.Endpoint = previous.Endpoint
	}
	mailServerChanged := input.Host != previous.Host || input.Port != previous.Port || input.TLSMode != previous.TLSMode
	if input.Username == "" {
		input.Password = ""
	} else if input.Password == "" && previous.Password != "" {
		if mailServerChanged {
			return input, inputerror.Invalid("notification.smtp_password_reenter")
		}
		input.Password = previous.Password
	}
	if endpointChanged && ((input.Token == "" && previous.Token != "" && !input.ClearToken) || (input.Secret == "" && previous.Secret != "" && !input.ClearSecret)) {
		return input, inputerror.Invalid("notification.endpoint_secret_reenter")
	}
	if input.ClearSecret {
		input.Secret = ""
	} else if input.Secret == "" {
		input.Secret = previous.Secret
	}
	if input.ClearToken {
		input.Token = ""
	} else if input.Token == "" {
		input.Token = previous.Token
	}
	input.ClearSecret, input.ClearToken = false, false
	return input, nil
}
