package config

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	"vogo/utility/snowflake"
)

// recordConfigChangesTx 在保存前记录实际发生变化的配置；值没变的保存不留记录。
func recordConfigChangesTx(ctx context.Context, tx gdb.TX, tenant string, in model.ConfigUpdateInput) error {
	keys := append(slices.Collect(maps.Keys(in.Values)), in.Reset...)
	previous, err := configValuesTx(ctx, tx, tenant, keys)
	if err != nil {
		return err
	}
	for key, value := range in.Values {
		old, customized := previous[key]
		if def, _ := DefinitionFor(key); def.Kind == KindSecret {
			// 密文配置只记「已设置」（空串），不记内容；每次提交都是新值，总是记一条。
			change := do.SysConfigChange{NewValue: ""}
			if customized {
				change.OldValue = ""
			}
			if err := insertConfigChangeTx(ctx, tx, tenant, key, change); err != nil {
				return err
			}
			continue
		}
		if customized && old == value {
			continue
		}
		change := do.SysConfigChange{NewValue: value}
		if customized {
			change.OldValue = old
		}
		if err := insertConfigChangeTx(ctx, tx, tenant, key, change); err != nil {
			return err
		}
	}
	for _, key := range in.Reset {
		old, customized := previous[key]
		if !customized {
			continue
		}
		if def, _ := DefinitionFor(key); def.Kind == KindSecret {
			old = ""
		}
		if err := insertConfigChangeTx(ctx, tx, tenant, key, do.SysConfigChange{OldValue: old}); err != nil {
			return err
		}
	}
	return nil
}

func insertConfigChangeTx(ctx context.Context, tx gdb.TX, tenant, key string, change do.SysConfigChange) error {
	change.Id, change.TenantId, change.ConfigKey, change.CreatedBy = snowflake.GenID(), tenant, key, bizctx.UserID(ctx)
	_, err := dao.SysConfigChange.Ctx(ctx).TX(tx).Data(change).Insert()
	return err
}

// changes 返回当前租户当前页面的配置变更记录，最新的在前。
func (s *Service) changes(ctx context.Context, page string, in model.ConfigChangeListInput) (*model.ConfigChangeListOutput, error) {
	tenant := bizctx.TenantIDOrDefault(ctx)
	output := &model.ConfigChangeListOutput{Items: []model.ConfigChangeItem{}}
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		query := dao.SysConfigChange.Ctx(ctx).TX(tx).Where(do.SysConfigChange{TenantId: tenant})
		admin, err := systemaccess.CurrentPlatformAdminTx(ctx, tx)
		if err != nil {
			return err
		}
		var keys []string
		for _, def := range visibleDefinitions(tenant, admin) {
			if settingPage(def) == page {
				keys = append(keys, def.Key)
			}
		}
		if len(keys) == 0 {
			return nil
		}
		query = query.WhereIn("config_key", keys)
		if key := strings.TrimSpace(in.Key); key != "" {
			query = query.Where(do.SysConfigChange{ConfigKey: key})
		}
		total, err := query.Count()
		if err != nil {
			return err
		}
		output.Total = total
		var rows []struct {
			Id        int64       `json:"id"`
			ConfigKey string      `json:"config_key"`
			OldValue  *string     `json:"old_value"`
			NewValue  *string     `json:"new_value"`
			CreatedBy int64       `json:"created_by"`
			CreatedAt *gtime.Time `json:"created_at"`
		}
		if err := query.Fields("id, config_key, old_value, new_value, created_by, created_at").
			Order(listfilter.Order(ctx, "configChange", "", "created_at DESC, id DESC")).Limit((in.Page-1)*in.PageSize, in.PageSize).Scan(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			def, _ := DefinitionFor(row.ConfigKey)
			output.Items = append(output.Items, model.ConfigChangeItem{
				AuditInfo: model.AuditInfo{CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt},
				Id:        row.Id, Key: row.ConfigKey, Name: i18n.T(ctx, NameKey(def.Key), nil), OldValue: row.OldValue, NewValue: row.NewValue,
				Secret: def.Kind == KindSecret,
			})
		}
		return audituser.Fill(ctx, tenant, output.Items, func(item *model.ConfigChangeItem) *model.AuditInfo {
			return &item.AuditInfo
		})
	})
	return output, err
}
