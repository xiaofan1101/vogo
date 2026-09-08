package service

import (
	"context"
	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gconv"
	"strings"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/fieldpolicy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/security/jobpayload"
	"vogo/utility"
)

const notificationChannelPurpose = "notification_channel.settings"
const notificationPayloadPurpose = "notification_delivery.payload"

type sNotificationCenter struct{}

var notificationCenterService = &sNotificationCenter{}

func NotificationCenter() *sNotificationCenter { return notificationCenterService }

func requireNotificationPermission(ctx context.Context, code string) error {
	ok, err := Menu().HasAnyAccessCode(ctx, userIdFromContext(ctx), []string{code})
	if err != nil {
		return err
	}
	if !ok {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "没有通知管理权限")
	}
	return nil
}
func notificationChannelTx(ctx context.Context, tx gdb.TX, tenant, channel string) (entity.NotificationChannel, model.NotificationChannelInput, error) {
	var row entity.NotificationChannel
	var config model.NotificationChannelInput
	err := dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: tenant, Channel: channel}).Fields("id,channel,status,settings").Scan(&row)
	if err != nil && !isNoRowsError(err) {
		return row, config, err
	}
	if row.Id == 0 {
		return row, config, nil
	}
	key, err := jobpayload.Key(ctx)
	if err != nil {
		return row, config, err
	}
	plain, _, err := jobpayload.DecryptJSONObject(key, tenant, row.Id, notificationChannelPurpose, row.Settings.Map())
	if err != nil {
		return row, config, err
	}
	err = gconv.Scan(plain, &config)
	config.Channel = row.Channel
	config.Status = row.Status
	return row, config, err
}
func (s *sNotificationCenter) Channels(ctx context.Context) ([]model.NotificationChannelItem, error) {
	if err := requireNotificationPermission(ctx, "notification:channel:list"); err != nil {
		return nil, err
	}
	result := []model.NotificationChannelItem{{Channel: "inbox", Status: 1}}
	err := Tenant().WithTenantContext(ctx, tenantIdFromContext(ctx), func(ctx context.Context, tx gdb.TX) error {
		for _, channel := range externalNotificationChannels {
			row, config, err := notificationChannelTx(ctx, tx, tenantIdFromContext(ctx), channel)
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
				item.ChatID = config.ChatID
				item.HasSigningSecret = config.Secret != ""
				item.HasSecret = config.Password != "" || config.Token != ""
			}
			result = append(result, item)
		}
		return nil
	})
	return result, err
}
func (s *sNotificationCenter) SaveChannel(ctx context.Context, input model.NotificationChannelInput) error {
	if err := requireNotificationPermission(ctx, "notification:channel:manage"); err != nil {
		return err
	}
	input.Host = strings.TrimSpace(input.Host)
	input.From = strings.TrimSpace(input.From)
	input.Endpoint = strings.TrimSpace(input.Endpoint)
	tenant := tenantIdFromContext(ctx)
	return Tenant().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		// Tenant row serializes channel creation and configuration changes.
		if err := lockNotificationTenantTx(ctx, tx, tenant); err != nil {
			return err
		}
		row, previous, err := notificationChannelTx(ctx, tx, tenant, input.Channel)
		if err != nil {
			return err
		}
		id := row.Id
		if id == 0 {
			id = utility.GenID()
		}
		if input.Username == "" {
			input.Password = ""
		} else if input.Password == "" {
			input.Password = previous.Password
		}
		if input.Endpoint == "" {
			input.Endpoint = previous.Endpoint
		}
		if input.ClearSecret {
			input.Secret = ""
		} else if input.Secret == "" {
			input.Secret = previous.Secret
		}
		input.ClearSecret = false
		if input.Token == "" {
			input.Token = previous.Token
		}
		if err := validateNotificationChannel(input); err != nil {
			return err
		}
		if input.Status == 1 && ((input.Channel == "email" && (input.Username == "") != (input.Password == "")) || (input.Channel == "sms" && input.Token == "")) {
			return deletedDataInputError("渠道认证信息不完整")
		}
		if strings.ContainsAny(input.Token, "\r\n") {
			return deletedDataInputError("网关 Token 格式无效")
		}
		key, err := jobpayload.Key(ctx)
		if err != nil {
			return err
		}
		encrypted, err := jobpayload.EncryptJSONObject(key, tenant, id, notificationChannelPurpose, gconv.Map(input))
		if err != nil {
			return err
		}
		data := do.NotificationChannel{TenantId: tenant, Channel: input.Channel, Status: input.Status, Settings: gjson.New(encrypted), UpdatedBy: userIdFromContext(ctx)}
		if row.Id != 0 {
			_, err = dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: tenant, Id: id}).Data(data).Update()
		} else {
			data.Id = id
			data.CreatedBy = userIdFromContext(ctx)
			_, err = dao.NotificationChannel.Ctx(ctx).TX(tx).Data(data).Insert()
		}
		return err
	})
}

func (s *sNotificationCenter) Templates(ctx context.Context, keyword string) ([]model.NotificationTemplateItem, error) {
	if err := requireNotificationPermission(ctx, "notification:send"); err != nil {
		return nil, err
	}
	items := make([]model.NotificationTemplateItem, 0)
	q := dao.SmsTemplate.Ctx(ctx).Where(do.SmsTemplate{TenantId: tenantIdFromContext(ctx), Status: 1}).Fields("id,name,content").Order("id").Limit(100)
	if keyword != "" {
		q = q.Where(fieldpolicy.KeywordSQL(ctx, "name ILIKE ?"), "%"+keyword+"%")
	}
	if err := q.Scan(&items); err != nil {
		return nil, err
	}
	for i := range items {
		items[i].Variables = smsTemplateVariables(items[i].Content)
	}
	return items, nil
}

func (s *sNotificationCenter) ChannelOptions(ctx context.Context) ([]model.NotificationChannelOption, error) {
	if err := requireNotificationPermission(ctx, "notification:send"); err != nil {
		return nil, err
	}
	result := []model.NotificationChannelOption{{Channel: "inbox", Status: 1}}
	err := Tenant().WithTenantContext(ctx, tenantIdFromContext(ctx), func(ctx context.Context, tx gdb.TX) error {
		for _, channel := range externalNotificationChannels {
			row, config, err := notificationChannelTx(ctx, tx, tenantIdFromContext(ctx), channel)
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
