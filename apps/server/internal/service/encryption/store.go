// Package encryption 是后台「Server中心 → 加密主密钥」：保存主密钥配置、自检、给各节点提供配置，以及换主密钥后的重新加密任务。
// 加解密本身在 internal/library/envelope。
package encryption

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/utility/snowflake"
)

// settingsKey 是平台系统配置里存加密配置的键（不在系统配置页显示，由「Server中心 → 加密主密钥」页维护）。
const settingsKey = "encryption.settings"

// localKeysKey 是平台系统配置里登记后台生成过的本地主密钥的键：只存指纹和生成时间，不存密钥内容。
// Server 节点只接受同步进来的已登记主密钥（或当前、历史主密钥），只能改 Redis 的人塞不进别的主密钥文件。
const localKeysKey = "encryption.local_keys"

// localKeyRecord 是一把登记过的本地主密钥。
type localKeyRecord struct {
	Fingerprint string `json:"fingerprint"`
	GeneratedAt string `json:"generatedAt"`
}

// loadSettings 读平台的加密配置；没保存过时返回默认值（没有主密钥）。
func loadSettings(ctx context.Context) (envelope.Settings, error) {
	settings := envelope.DefaultSettings()
	value, err := loadConfigValue(ctx, settingsKey)
	if err != nil || value == "" {
		return settings, err
	}
	if err := json.Unmarshal([]byte(value), &settings); err != nil {
		return settings, gerror.Wrap(err, "parse encryption settings")
	}
	return settings, nil
}

// loadLocalKeyRecords 读登记过的本地主密钥。
func loadLocalKeyRecords(ctx context.Context) ([]localKeyRecord, error) {
	value, err := loadConfigValue(ctx, localKeysKey)
	if err != nil || value == "" {
		return nil, err
	}
	var records []localKeyRecord
	if err := json.Unmarshal([]byte(value), &records); err != nil {
		return nil, gerror.Wrap(err, "parse local master key records")
	}
	return records, nil
}

// registerLocalKey 登记一把新生成的本地主密钥（已登记的不重复记）。
func registerLocalKey(ctx context.Context, record localKeyRecord, userID int64) error {
	return tenancy.Service().WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		records, err := loadLocalKeyRecordsTx(ctx, tx)
		if err != nil {
			return err
		}
		for _, existing := range records {
			if existing.Fingerprint == record.Fingerprint {
				return nil
			}
		}
		value, err := json.Marshal(append(records, record))
		if err != nil {
			return err
		}
		return saveConfigValueTx(ctx, tx, localKeysKey, string(value), userID)
	})
}

func loadLocalKeyRecordsTx(ctx context.Context, tx gdb.TX) ([]localKeyRecord, error) {
	value, err := configValueTx(ctx, tx, localKeysKey)
	if err != nil || value == "" {
		return nil, err
	}
	var records []localKeyRecord
	if err := json.Unmarshal([]byte(value), &records); err != nil {
		return nil, gerror.Wrap(err, "parse local master key records")
	}
	return records, nil
}

func loadConfigValue(ctx context.Context, key string) (string, error) {
	var value string
	err := tenancy.Service().WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		value, err = configValueTx(ctx, tx, key)
		return err
	})
	return value, err
}

func configValueTx(ctx context.Context, tx gdb.TX, key string) (string, error) {
	var row struct {
		Value string `json:"value"`
	}
	err := dao.SysConfig.Ctx(ctx).TX(tx).Fields("value").
		Where(do.SysConfig{TenantId: consts.DefaultTenantId, Key: key}).Scan(&row)
	if err != nil && !pgmodel.IsNoRows(err) {
		return "", err
	}
	return row.Value, nil
}

// saveSettingsTx 在平台租户事务里保存加密配置。
func saveSettingsTx(ctx context.Context, tx gdb.TX, settings envelope.Settings, userID int64) error {
	value, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	return saveConfigValueTx(ctx, tx, settingsKey, string(value), userID)
}

// saveConfigValueTx 写平台系统配置里加密分组的一项（不在系统配置页显示）。
func saveConfigValueTx(ctx context.Context, tx gdb.TX, key, value string, userID int64) error {
	var row struct {
		Id int64 `json:"id"`
	}
	err := dao.SysConfig.Ctx(ctx).TX(tx).Fields("id").
		Where(do.SysConfig{TenantId: consts.DefaultTenantId, Key: key}).Scan(&row)
	if err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if row.Id > 0 {
		_, err = dao.SysConfig.Ctx(ctx).TX(tx).Where(do.SysConfig{Id: row.Id, TenantId: consts.DefaultTenantId}).
			Data(do.SysConfig{Value: value, UpdatedBy: userID}).Update()
		return err
	}
	_, err = dao.SysConfig.Ctx(ctx).TX(tx).Data(do.SysConfig{
		Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, GroupName: "encryption", Name: key,
		Key: key, Value: value, Type: "json", Status: 1, CreatedBy: userID, UpdatedBy: userID,
	}).Insert()
	return err
}
