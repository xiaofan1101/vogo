package system

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	"vogo/internal/tenancy"
)

// UserPreferencesMaxBytes 偏好设置 JSON 的长度上限。前端只保存与默认值不同的项，
// 整份偏好设置约 3KB（全部选项都改过也不会更大），16KB 留足余量，同时挡住把这一列当作任意存储使用。
const UserPreferencesMaxBytes = 16 * 1024

// GetPreferences 返回当前用户保存的偏好设置；没有保存过时返回 nil，前端使用默认值。
func (s *sUser) GetPreferences(ctx context.Context) (map[string]any, error) {
	var row struct {
		Preferences *gjson.Json `json:"preferences"`
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	if err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		return dao.AdminUser.Ctx(ctx).TX(tx).
			Fields(dao.AdminUser.Columns().Preferences).
			Where(do.AdminUser{Id: bizctx.UserID(ctx), TenantId: tenant}).
			Scan(&row)
	}); err != nil {
		if dbmodel.IsNoRows(err) {
			return nil, gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
		}
		return nil, err
	}
	if row.Preferences == nil || row.Preferences.IsNil() {
		return nil, nil
	}
	return row.Preferences.Map(), nil
}

// SavePreferences 保存当前用户的偏好设置，内容由前端定义，后端只限制长度；为空时写入 NULL，表示全部使用默认值。
// 偏好设置随界面操作频繁保存，不更新用户记录的修改时间和修改人，免得用户列表里的修改时间失去意义。
func (s *sUser) SavePreferences(ctx context.Context, preferences map[string]any) error {
	var value any
	if len(preferences) > 0 {
		encoded, err := json.Marshal(preferences)
		if err != nil {
			return inputerror.Invalid("偏好设置格式无效")
		}
		if len(encoded) > UserPreferencesMaxBytes {
			return inputerror.Invalid("偏好设置内容过多，无法保存")
		}
		value = string(encoded)
	}
	tenant := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		columns := dao.AdminUser.Columns()
		// Unscoped 关闭自动写入修改时间，软删除条件随之关闭，这里补上。
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().
			Where(do.AdminUser{Id: bizctx.UserID(ctx), TenantId: tenant}).
			WhereNull(columns.DeletedAt).
			// 只写这一列；do 结构体会跳过 nil 字段，清空时写不进 NULL。
			Data(columns.Preferences, value).
			Update()
		return err
	})
}
