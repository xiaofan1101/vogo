package config

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/security/ipallowlist"
)

// checkIPAllowlistSetting 保存后台登录 IP 白名单时，名单必须包含保存人当前的 IP，否则保存后自己马上就用不了后台。
// 清空名单（保存空值或恢复默认）表示不限制，总是允许。
func checkIPAllowlistSetting(ctx context.Context, in model.ConfigSaveInput) error {
	value, ok := in.Values[AdminIPAllowlistKey]
	if !ok {
		return nil
	}
	list, err := ipallowlist.Parse(value)
	if err != nil {
		return inputerror.Invalid(err.Error())
	}
	clientIP := bizctx.ClientIP(ctx)
	if list.Allows(clientIP) {
		return nil
	}
	if clientIP == "" {
		return inputerror.Invalid("取不到你当前的 IP，不能设置后台登录 IP 白名单")
	}
	return inputerror.Invalid(fmt.Sprintf("后台登录 IP 白名单里没有你当前的 IP（%s），保存后你将无法使用后台，请先把它加进名单", clientIP))
}

// ClearAdminIPAllowlistTx 清空租户的后台登录 IP 白名单（恢复默认，不限制），返回原来是否设了名单。
// 用于平台重置租户管理员密码时帮租户解除自锁：租户管理员换了网络、名单又设错时，自己已经进不了后台。清空写一条配置变更记录。
func (s *sConfig) ClearAdminIPAllowlistTx(ctx context.Context, tx gdb.TX, tenant string) (bool, error) {
	if strings.TrimSpace(s.RuntimeStringForTenantTx(ctx, tx, tenant, AdminIPAllowlistKey, "")) == "" {
		return false, nil
	}
	if err := recordConfigChangesTx(ctx, tx, tenant, model.ConfigSaveInput{Reset: []string{AdminIPAllowlistKey}}); err != nil {
		return false, err
	}
	if _, err := dao.SysConfig.Ctx(ctx).TX(tx).Unscoped().Where(do.SysConfig{TenantId: tenant, Key: AdminIPAllowlistKey}).Delete(); err != nil {
		return false, err
	}
	return true, nil
}
