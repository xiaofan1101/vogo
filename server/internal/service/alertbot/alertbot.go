// Package alertbot 管理告警机器人，并给系统监控告警和任务中心告警提供展开目的地、发送和限速排队的规则。
// 机器人的协议、限速和账号对应在公共发送能力 service/bot 里，这里只存告警自己的配置，与通知中心的渠道配置无关。
package alertbot

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/lib/pq"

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
	"vogo/internal/service/audituser"
	"vogo/internal/service/bot"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

const (
	owner           = "alert"
	settingsPurpose = "alert_bot.settings"
	// maxTenantBots 是每个租户的告警机器人上限，只防止无限增加。
	maxTenantBots = 50
	maxNameLength = 100
)

// ManageCodes 是能管理告警机器人的权限码：两种告警规则的管理权限有其一即可。
var ManageCodes = []string{"monitor:alert-rule:manage", "job-center:alert:manage"}

func init() {
	envelope.RegisterField(envelope.Field{Table: "shared.alert_bot", Column: "settings", JSON: true})
	bot.RegisterOwner(owner, bot.Owner{Load: loadTx, Authorize: authorize})
}

func authorize(ctx context.Context) error {
	allowed, err := systemaccess.HasAnyAccessCode(ctx, bizctx.UserID(ctx), ManageCodes)
	if err != nil {
		return err
	}
	if !allowed {
		return inputerror.New(consts.CodeNoPermission, "alert_bot.permission_denied")
	}
	return nil
}

func loadTx(ctx context.Context, tx gdb.TX, tenant string, id int64) (botplatform.Config, bool, error) {
	row, err := rowTx(ctx, tx, tenant, id, false)
	if err != nil || row.Id == 0 {
		return botplatform.Config{}, false, err
	}
	config, err := bot.DecryptConfig(ctx, tenant, row.Id, settingsPurpose, row.Settings)
	return config, row.Status == consts.StatusEnabled, err
}

func rowTx(ctx context.Context, tx gdb.TX, tenant string, id int64, lock bool) (entity.AlertBot, error) {
	var row entity.AlertBot
	query := dao.AlertBot.Ctx(ctx).TX(tx).Where(do.AlertBot{TenantId: tenant, Id: id})
	if lock {
		query = query.LockUpdate()
	}
	err := query.Scan(&row)
	if pgmodel.IsNoRows(err) {
		err = nil
	}
	return row, err
}

// Input 是新增、修改告警机器人的内容；新增时 ID 为 0。
type Input struct {
	ID     int64
	Name   string
	Status int
	Remark string
	Config botplatform.Config
}

// Item 是列表里的一条告警机器人，不含密钥和地址。
type Item struct {
	model.AuditInfo
	ID     int64
	Name   string
	Status int
	Remark string
	Config botplatform.PublicConfig
}

// Option 是告警规则里选告警机器人用的选项，不含配置内容。
type Option struct {
	ID       int64
	Name     string
	Platform string
	Status   int
	// HasApp 表示启用了机器人应用，选了它才能私信。
	HasApp bool
}

// List 返回本租户全部告警机器人（最多 maxTenantBots 条，不分页）。
func List(ctx context.Context) ([]Item, error) {
	items := []Item{}
	tenant := bizctx.TenantIDOrDefault(ctx)
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		rows, err := rowsTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		for _, row := range rows {
			config, err := bot.DecryptConfig(ctx, tenant, row.Id, settingsPurpose, row.Settings)
			if err != nil {
				return err
			}
			items = append(items, Item{AuditInfo: model.AuditInfo{CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt},
				ID: row.Id, Name: row.Name, Status: row.Status, Remark: row.Remark, Config: botplatform.Public(config)})
		}
		return audituser.FillTx(ctx, tx, tenant, items, func(item *Item) *model.AuditInfo { return &item.AuditInfo })
	})
	return items, err
}

func rowsTx(ctx context.Context, tx gdb.TX, tenant string) ([]entity.AlertBot, error) {
	var rows []entity.AlertBot
	err := dao.AlertBot.Ctx(ctx).TX(tx).Where(do.AlertBot{TenantId: tenant}).Order("id DESC").Limit(maxTenantBots).Scan(&rows)
	if pgmodel.IsNoRows(err) {
		err = nil
	}
	return rows, err
}

// Options 返回告警规则可选的告警机器人。
func Options(ctx context.Context) ([]Option, error) {
	options := []Option{}
	tenant := bizctx.TenantIDOrDefault(ctx)
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		rows, err := rowsTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		for _, row := range rows {
			config, err := bot.DecryptConfig(ctx, tenant, row.Id, settingsPurpose, row.Settings)
			if err != nil {
				return err
			}
			options = append(options, Option{ID: row.Id, Name: row.Name, Platform: row.Platform, Status: row.Status,
				HasApp: config.App.Enabled && botplatform.SupportsPrivate(config.Platform)})
		}
		return nil
	})
	return options, err
}

// save 新增或修改一条告警机器人，返回编号。平台保存后不能改。
func save(ctx context.Context, input Input) (int64, error) {
	if err := authorize(ctx); err != nil {
		return 0, err
	}
	input.Name, input.Remark = strings.TrimSpace(input.Name), strings.TrimSpace(input.Remark)
	if input.Name == "" || len([]rune(input.Name)) > maxNameLength {
		return 0, inputerror.Invalid("alert_bot.name_invalid")
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	id := input.ID
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		var previous botplatform.Config
		if id != 0 {
			row, err := rowTx(ctx, tx, tenant, id, true)
			if err != nil {
				return err
			}
			if row.Id == 0 {
				return inputerror.Invalid("alert_bot.not_found")
			}
			if previous, err = bot.DecryptConfig(ctx, tenant, id, settingsPurpose, row.Settings); err != nil {
				return err
			}
		} else if err := ensureCapacityTx(ctx, tx, tenant); err != nil {
			return err
		}
		config, err := bot.PrepareConfigTx(ctx, tx, input.Config, previous)
		if err != nil {
			return err
		}
		data := do.AlertBot{Name: input.Name, Platform: config.Platform, Status: input.Status, Remark: input.Remark, UpdatedBy: bizctx.UserID(ctx)}
		if id == 0 {
			id = snowflake.GenID()
			data.Id, data.TenantId, data.CreatedBy = id, tenant, bizctx.UserID(ctx)
		}
		if data.Settings, err = bot.EncryptConfig(ctx, tenant, id, settingsPurpose, config); err != nil {
			return err
		}
		if data.Id != nil {
			_, err = dao.AlertBot.Ctx(ctx).TX(tx).Data(data).Insert()
		} else {
			err = pgmodel.RequireOne(dao.AlertBot.Ctx(ctx).TX(tx).Where(do.AlertBot{TenantId: tenant, Id: id}).Data(data).Update())
		}
		return nameConflict(err)
	})
	return id, err
}

// Create 新增告警机器人。
func Create(ctx context.Context, input Input) (int64, error) {
	input.ID = 0
	return save(ctx, input)
}

// Update 修改告警机器人；留空的密钥沿用已保存的值。
func Update(ctx context.Context, input Input) error {
	if input.ID <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	_, err := save(ctx, input)
	return err
}

func nameConflict(err error) error {
	// 分区上的索引名和父表不同，按约束名里共有的部分判断。
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" && strings.Contains(pqErr.Constraint, "alert_bot_name") {
		return inputerror.Invalid("alert_bot.name_exists")
	}
	return err
}

func ensureCapacityTx(ctx context.Context, tx gdb.TX, tenant string) error {
	// 锁住租户行，两个人同时新增时不会一起越过上限。
	if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenant}).Fields("id").LockUpdate().One(); err != nil {
		return err
	}
	count, err := dao.AlertBot.Ctx(ctx).TX(tx).Where(do.AlertBot{TenantId: tenant}).Count()
	if err != nil {
		return err
	}
	if count >= maxTenantBots {
		return inputerror.Invalid("alert_bot.too_many", i18n.Params{"max": maxTenantBots})
	}
	return nil
}

// SetStatus 启用或停用。停用后，发往它的告警记失败并写明原因。
func SetStatus(ctx context.Context, ids []int64, status int) error {
	return change(ctx, ids, func(ctx context.Context, tx gdb.TX, tenant string, id int64) error {
		return pgmodel.RequireOne(dao.AlertBot.Ctx(ctx).TX(tx).Where(do.AlertBot{TenantId: tenant, Id: id}).Data(do.AlertBot{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update())
	})
}

// Delete 删除告警机器人；还有告警规则在用时拒绝并列出规则名称。
func Delete(ctx context.Context, ids []int64) error {
	return change(ctx, ids, func(ctx context.Context, tx gdb.TX, tenant string, id int64) error {
		names, err := ruleNamesTx(ctx, tx, tenant, id)
		if err != nil {
			return err
		}
		if len(names) > 0 {
			return inputerror.Invalid("alert_bot.in_use", i18n.Params{"rules": strings.Join(names, "、")})
		}
		return pgmodel.RequireOne(dao.AlertBot.Ctx(ctx).TX(tx).Where(do.AlertBot{TenantId: tenant, Id: id}).Delete())
	})
}

func change(ctx context.Context, ids []int64, apply func(ctx context.Context, tx gdb.TX, tenant string, id int64) error) error {
	if err := authorize(ctx); err != nil {
		return err
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	slices.Sort(ids)
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			row, err := rowTx(ctx, tx, tenant, id, true)
			if err != nil {
				return err
			}
			if row.Id == 0 {
				return inputerror.Invalid("alert_bot.not_found")
			}
			if err = apply(ctx, tx, tenant, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// ruleNamesTx 返回在用一条告警机器人的告警规则名称，最多各 5 条。
func ruleNamesTx(ctx context.Context, tx gdb.TX, tenant string, id int64) ([]string, error) {
	const shown = 5
	var names []string
	reference := `["` + idText(id) + `"]`
	for _, rules := range []*gdb.Model{
		dao.MonitorAlertRule.Ctx(ctx).TX(tx).Where(do.MonitorAlertRule{TenantId: tenant}),
		dao.JobAlertRule.Ctx(ctx).TX(tx).Where(do.JobAlertRule{TenantId: tenant}),
	} {
		values, err := rules.Where("bot_ids @> ?::jsonb", reference).Fields("name").Order("id").Limit(shown).Array()
		if err != nil {
			return nil, err
		}
		for _, value := range values {
			names = append(names, value.String())
		}
	}
	return names, nil
}
