// Package encryption 是后台「加密主密钥」：保存主密钥配置、自检、给各节点提供配置，以及换主密钥后的重新加密任务。
// 加解密本身在 internal/library/envelope。
package encryption

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

// settingsKey 是平台系统配置里存加密配置的键（不在系统配置页显示，由「加密主密钥」页维护）。
const settingsKey = "encryption.settings"

// loadSettings 读平台的加密配置；没保存过时返回默认值（没有主密钥）。
func loadSettings(ctx context.Context) (envelope.Settings, error) {
	settings := envelope.DefaultSettings()
	err := tenancy.Service().WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		var row struct {
			Value string `json:"value"`
		}
		err := dao.SysConfig.Ctx(ctx).TX(tx).Fields("value").
			Where(do.SysConfig{TenantId: consts.DefaultTenantId, Key: settingsKey}).Scan(&row)
		if err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.Value == "" {
			return nil
		}
		if err := json.Unmarshal([]byte(row.Value), &settings); err != nil {
			return fmt.Errorf("parse encryption settings: %w", err)
		}
		return nil
	})
	return settings, err
}

// saveSettingsTx 在平台租户事务里保存加密配置。
func saveSettingsTx(ctx context.Context, tx gdb.TX, settings envelope.Settings, userID int64) error {
	value, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	var row struct {
		Id int64 `json:"id"`
	}
	err = dao.SysConfig.Ctx(ctx).TX(tx).Fields("id").
		Where(do.SysConfig{TenantId: consts.DefaultTenantId, Key: settingsKey}).Scan(&row)
	if err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if row.Id > 0 {
		_, err = dao.SysConfig.Ctx(ctx).TX(tx).Where(do.SysConfig{Id: row.Id, TenantId: consts.DefaultTenantId}).
			Data(do.SysConfig{Value: string(value), UpdatedBy: userID}).Update()
		return err
	}
	_, err = dao.SysConfig.Ctx(ctx).TX(tx).Data(do.SysConfig{
		Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, GroupName: "encryption", Name: "encryption.settings",
		Key: settingsKey, Value: string(value), Type: "json", Status: 1, CreatedBy: userID, UpdatedBy: userID,
	}).Insert()
	return err
}
