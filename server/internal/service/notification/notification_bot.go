package notification

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/bot"
	notificationchannel "vogo/internal/service/notification/channel"
	"vogo/utility/snowflake"
)

// botOwner 是通知渠道的机器人配置在公共发送能力里登记的名字，配置编号是渠道编号（notification_channel.id）。
const botOwner = "notification"

func init() {
	bot.RegisterOwner(botOwner, bot.Owner{
		Load: func(ctx context.Context, tx gdb.TX, tenant string, id int64) (botplatform.Config, bool, error) {
			var row entity.NotificationChannel
			err := dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: tenant, Id: id}).Fields("id,channel,status,settings").Scan(&row)
			return decryptBotChannel(ctx, tenant, row, err)
		},
		Authorize: func(ctx context.Context) error {
			return requireNotificationPermission(ctx, "notification:channel:manage")
		},
	})
}

// botChannelNames 是企业聊天软件渠道的名称，写进报错提示。
var botChannelNames = map[string]i18n.Message{
	botplatform.Feishu: i18n.M("bot.platforms.feishu"), botplatform.Lark: i18n.M("bot.platforms.lark"), botplatform.WeCom: i18n.M("bot.platforms.wecom"),
	botplatform.DingTalk: i18n.M("bot.platforms.dingtalk"), botplatform.Telegram: i18n.M("bot.platforms.telegram"),
}

// isBotChannel 判断渠道是不是企业聊天软件：渠道编码就是平台编码。
func isBotChannel(channel string) bool { return botplatform.IsPlatform(channel) }

func decryptBotChannel(ctx context.Context, tenant string, row entity.NotificationChannel, err error) (botplatform.Config, bool, error) {
	if err != nil && !pgmodel.IsNoRows(err) {
		return botplatform.Config{}, false, err
	}
	if row.Id == 0 {
		return botplatform.Config{}, false, nil
	}
	config, err := bot.DecryptConfig(ctx, tenant, row.Id, notificationchannel.NotificationChannelPurpose, row.Settings)
	return config, row.Status == consts.StatusEnabled, err
}

// botChannelTx 读一个平台的渠道配置；还没配置时 row.Id 为 0。
func botChannelTx(ctx context.Context, tx gdb.TX, tenant, channel string) (entity.NotificationChannel, botplatform.Config, error) {
	var row entity.NotificationChannel
	err := dao.NotificationChannel.Ctx(ctx).TX(tx).Where(do.NotificationChannel{TenantId: tenant, Channel: channel}).Fields("id,channel,status,settings").Scan(&row)
	config, _, err := decryptBotChannel(ctx, tenant, row, err)
	return row, config, err
}

// UpdateBotChannel 保存一个平台的渠道配置。群机器人地址和机器人应用各自启停，都启用就都发。
func (s *NotificationCenterService) UpdateBotChannel(ctx context.Context, status int, input botplatform.Config) error {
	if err := requireNotificationPermission(ctx, "notification:channel:manage"); err != nil {
		return err
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if err := lockNotificationTenantTx(ctx, tx, tenant); err != nil {
			return err
		}
		row, previous, err := botChannelTx(ctx, tx, tenant, input.Platform)
		if err != nil {
			return err
		}
		config, err := bot.PrepareConfigTx(ctx, tx, input, previous)
		if err != nil {
			return err
		}
		id := row.Id
		if id == 0 {
			id = snowflake.GenID()
		}
		settings, err := bot.EncryptConfig(ctx, tenant, id, notificationchannel.NotificationChannelPurpose, config)
		if err != nil {
			return err
		}
		return saveChannelTx(ctx, tx, row.Id == 0, do.NotificationChannel{Id: id, TenantId: tenant, Channel: config.Platform, Status: status, Settings: settings})
	})
}

// botDestinationsTx 返回一条公告在这个平台要发到的全部地方；配置里开了私信时加上公告的接收人。
func botDestinationsTx(ctx context.Context, tx gdb.TX, tenant, channel string, users []int64) ([]bot.Destination, error) {
	row, config, err := botChannelTx(ctx, tx, tenant, channel)
	if err != nil {
		return nil, err
	}
	if !config.App.PrivateMessage {
		users = nil
	}
	return bot.DestinationsTx(ctx, tx, tenant, bot.ConfigRef{Owner: botOwner, ID: row.Id}, users)
}

// enqueueBotDeliveriesTx 给一个平台的每个目的地各写一条投递。目的地在发布时固定：以后改了配置，排队中的不会改发到别处。
func enqueueBotDeliveriesTx(ctx context.Context, tx gdb.TX, tenant, channel string, notice entity.AdminNotice, users []int64) error {
	destinations, err := botDestinationsTx(ctx, tx, tenant, channel, users)
	if err != nil {
		return err
	}
	if len(destinations) == 0 {
		return inputerror.Invalid("notification.bot_target_required", i18n.Params{"channel": botChannelNames[channel]})
	}
	now := time.Now()
	for _, destination := range destinations {
		if err = botplatform.ValidateContent(channel, destination.Kind, botplatform.Message{Title: notice.Title, Content: notice.Content, OccurredAt: now}); err != nil {
			return err
		}
		id := snowflake.GenID()
		payload, err := envelope.EncryptJSONObject(ctx, tenant, id, notificationchannel.NotificationPayloadPurpose,
			map[string]any{"content": notice.Content, "occurredAt": now.Format(time.RFC3339)})
		if err != nil {
			return err
		}
		if _, err = dao.NotificationDelivery.Ctx(ctx).TX(tx).Data(do.NotificationDelivery{Id: id, TenantId: tenant, NoticeId: notice.Id, UserId: destination.UserID,
			Title: notice.Title, UserName: destination.Name, Channel: channel, ReceiverMasked: destination.Name, TargetKey: destination.Key,
			Payload: gjson.New(payload), Status: "queued", CreatedBy: bizctx.UserID(ctx)}).InsertIgnore(); err != nil {
			return err
		}
	}
	return nil
}

// botDeliveryError 带着机器人发送结果的原因和可以再发的时间，交给投递收尾写进记录。
type botDeliveryError struct{ result bot.Result }

func (e *botDeliveryError) Error() string {
	return "机器人消息没有送达: " + e.result.Reason.Key
}

// sendBotDelivery 发一条机器人投递，返回 sent、failed、unknown、cancelled，或限速时的 retry。
func sendBotDelivery(ctx context.Context, row entity.NotificationDelivery, channelID int64, payload map[string]any) (string, error) {
	occurredAt, _ := time.Parse(time.RFC3339, gconv.String(payload["occurredAt"]))
	kind, _, _ := strings.Cut(row.TargetKey, ":")
	result, err := bot.Default().Send(ctx, row.TenantId, bot.ConfigRef{Owner: botOwner, ID: channelID},
		bot.Destination{Kind: kind, Key: row.TargetKey, Name: row.UserName, UserID: row.UserId},
		bot.Message{Title: row.Title, Content: gconv.String(payload["content"]), OccurredAt: occurredAt.Local()}, bot.SendKey("notice", row.Id))
	if err != nil {
		// 读不到配置（主密钥、数据库暂时不可用）时消息没有发出，过一会儿再试。
		result = bot.Result{Status: bot.StatusRetry, Reason: i18n.M("bot.reason_config_unavailable"), RetryAfter: time.Minute}
	}
	if result.Status == bot.StatusSent {
		return result.Status, nil
	}
	return result.Status, &botDeliveryError{result: result}
}

// botChannelOptionTx 返回发布公告时这个平台渠道的状态和会发到的地方。
func botChannelOptionTx(ctx context.Context, tx gdb.TX, tenant, channel string) (model.NotificationChannelOption, error) {
	row, config, err := botChannelTx(ctx, tx, tenant, channel)
	if err != nil {
		return model.NotificationChannelOption{}, err
	}
	option := model.NotificationChannelOption{Channel: channel, Status: consts.StatusDisabled}
	if row.Id == 0 {
		return option, nil
	}
	destinations, err := botDestinationsTx(ctx, tx, tenant, channel, nil)
	option.Status, option.Targets = row.Status, botTargetNames(destinations)
	option.PrivateMessage = config.App.Enabled && config.App.PrivateMessage
	return option, err
}

// botTargetNames 返回一个平台配置会发到的地方的名称，发布公告时给发布人看。
func botTargetNames(destinations []bot.Destination) []string {
	names := make([]string, 0, len(destinations))
	for _, destination := range destinations {
		names = append(names, destination.Name)
	}
	return names
}
