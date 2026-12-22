package flowcenter

import (
	"context"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/bot"
	notificationinbox "vogo/internal/service/notification/inbox"
	"vogo/internal/service/notification/preference"
	"vogo/utility/snowflake"
)

const (
	// botOwner 是流程机器人在公共发送能力里登记的名字，也是发送队列里的来源模块。
	botOwner          = "flow"
	botSettingPurpose = "flow_bot.settings"
	botManageCode     = "flow:bot:manage"
)

func init() {
	envelope.RegisterField(envelope.Field{Table: "shared.flow_bot", Column: "settings", JSON: true})
	bot.RegisterOwner(botOwner, bot.Owner{
		Load: func(ctx context.Context, tx gdb.TX, tenant string, id int64) (botplatform.Config, bool, error) {
			row, err := flowBotTx(ctx, tx, tenant)
			if err != nil || row.Id == 0 || row.Id != id {
				return botplatform.Config{}, false, err
			}
			config, err := bot.DecryptConfig(ctx, tenant, row.Id, botSettingPurpose, row.Settings)
			return config, row.Status == consts.StatusEnabled, err
		},
		Authorize: func(ctx context.Context) error { return require(ctx, botManageCode) },
	})
}

func flowBotTx(ctx context.Context, tx gdb.TX, tenant string) (entity.FlowBot, error) {
	var row entity.FlowBot
	err := optional(dao.FlowBot.Ctx(ctx).TX(tx).Where(do.FlowBot{TenantId: tenant}).Scan(&row))
	return row, err
}

// BotSetting 是本租户的流程机器人；还没配置时 ID 为 0、Config 为空。
type BotSetting struct {
	ID     int64
	Status int
	Config *botplatform.PublicConfig
	// AdminOrigin 是私信里「查看流程」链接用的后台地址，没有时私信不带链接。
	AdminOrigin string
}

// Bot 返回流程机器人的设置，不含密钥。
func (s *Service) Bot(ctx context.Context) (BotSetting, error) {
	setting := BotSetting{Status: consts.StatusDisabled}
	if err := require(ctx, botManageCode); err != nil {
		return setting, err
	}
	err := transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		setting.AdminOrigin = configSvc.AdminOriginTx(ctx, tx, tenant)
		row, err := flowBotTx(ctx, tx, tenant)
		if err != nil || row.Id == 0 {
			return err
		}
		config, err := bot.DecryptConfig(ctx, tenant, row.Id, botSettingPurpose, row.Settings)
		if err != nil {
			return err
		}
		view := botplatform.Public(config)
		setting.ID, setting.Status, setting.Config = row.Id, row.Status, &view
		return nil
	})
	return setting, err
}

// SaveBot 保存流程机器人。只用机器人应用私信，不发群：审批内容涉及个人。换平台时要重新填写密钥。
func (s *Service) SaveBot(ctx context.Context, status int, input botplatform.Config) error {
	if err := require(ctx, botManageCode); err != nil {
		return err
	}
	if !botplatform.SupportsPrivate(input.Platform) {
		return invalid("flow.bot_platform_unsupported")
	}
	input.Webhook, input.App.Groups, input.App.PrivateMessage, input.App.Enabled = botplatform.WebhookConfig{}, nil, false, true
	return transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		tenant := bizctx.TenantID(ctx)
		// 锁住租户行：两个人同时第一次保存时不会撞上唯一约束。
		if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenant}).Fields("id").LockUpdate().One(); err != nil {
			return err
		}
		row, err := flowBotTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		id, previous := row.Id, botplatform.Config{}
		if id != 0 {
			if previous, err = bot.DecryptConfig(ctx, tenant, id, botSettingPurpose, row.Settings); err != nil {
				return err
			}
			// 每个租户只有一条，允许直接换平台；换了平台就是新的应用，不沿用旧密钥。
			if previous.Platform != input.Platform {
				previous = botplatform.Config{}
			}
		} else {
			id = snowflake.GenID()
		}
		config, err := bot.PrepareConfigTx(ctx, tx, input, previous)
		if err != nil {
			return err
		}
		settings, err := bot.EncryptConfig(ctx, tenant, id, botSettingPurpose, config)
		if err != nil {
			return err
		}
		data := do.FlowBot{Platform: config.Platform, Status: status, Settings: settings, UpdatedBy: bizctx.UserID(ctx)}
		if row.Id == 0 {
			data.Id, data.TenantId, data.CreatedBy = id, tenant, bizctx.UserID(ctx)
			_, err = dao.FlowBot.Ctx(ctx).TX(tx).Data(data).Insert()
			return err
		}
		if err = one(dao.FlowBot.Ctx(ctx).TX(tx).Where(do.FlowBot{TenantId: tenant, Id: id}).Data(data).Update()); err != nil || status == consts.StatusEnabled {
			return err
		}
		return bot.CancelTx(ctx, tx, tenant, bot.ConfigRef{Owner: botOwner, ID: id})
	})
}

// remindByBotTx 把一条流程站内信同时放进机器人发送队列，私信给同一个人。没有启用流程机器人、本人关闭了「待办任务」时什么也不做。
// 放在保存点里：主密钥或 KMS 暂时不可用时只少一条私信，不影响流程流转和站内信。
func remindByBotTx(ctx context.Context, tx gdb.TX, i entity.FlowInstance, user int64, key string, text notificationinbox.SystemText) {
	err := tx.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		row, err := flowBotTx(ctx, tx, i.TenantId)
		if err != nil || row.Id == 0 || row.Status != consts.StatusEnabled {
			return err
		}
		switches, err := preference.UserTx(ctx, tx, i.TenantId, user)
		if err != nil || !switches.TodoTask {
			return err
		}
		ref := bot.ConfigRef{Owner: botOwner, ID: row.Id}
		destinations, err := bot.DestinationsTx(ctx, tx, i.TenantId, ref, []int64{user})
		if err != nil {
			return err
		}
		message := bot.Message{Title: i18n.Text(i18n.Default, text.TitleKey, text.Params), Content: i18n.Text(i18n.Default, text.ContentKey, text.Params), OccurredAt: time.Now(), Link: flowLink(configSvc.AdminOriginTx(ctx, tx, i.TenantId), i.Id)}
		return bot.EnqueueTx(ctx, tx, i.TenantId, ref, destinations, message, bot.Source{Kind: botOwner, Key: key})
	})
	if err != nil {
		g.Log().Warningf(ctx, "流程提醒没有放进机器人发送队列 tenant=%s instance=%s error=%s", i.TenantId, strconv.FormatInt(i.Id, 10), safelog.DiagnosticError(err))
	}
}

// flowLink 是私信末尾的「查看流程」：打开后台的收件箱页（谁都能进），由页面直接弹出这个流程的详情，没登录时先登录。
// 后台地址不知道时不带链接。
func flowLink(origin string, instance int64) bot.Link {
	if origin == "" {
		return bot.Link{}
	}
	return bot.Link{Text: i18n.Text(i18n.Default, "flow.bot_view_flow", nil), URL: origin + "/admin/inbox?flow=" + strconv.FormatInt(instance, 10)}
}
