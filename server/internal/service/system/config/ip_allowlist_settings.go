package config

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/ipallowlist"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

// checkIPAllowlistSetting 保存后台登录 IP 白名单时，名单必须包含保存人当前的 IP，否则保存后自己马上就用不了后台。
// 清空名单（保存空值或恢复默认）表示不限制，总是允许。
func checkIPAllowlistSetting(ctx context.Context, in model.ConfigUpdateInput) error {
	value, ok := in.Values[AdminIPAllowlistKey]
	if !ok {
		return nil
	}
	list, err := ipallowlist.Parse(value)
	if err != nil {
		return err
	}
	clientIP := bizctx.ClientIP(ctx)
	if list.Allows(clientIP) {
		return nil
	}
	if clientIP == "" {
		return inputerror.Invalid("config.ip_allowlist_client_ip_unknown")
	}
	return inputerror.Invalid("config.ip_allowlist_missing_current", i18n.Params{"ip": clientIP})
}

// checkIPBlocklistSetting 保存全局 IP 黑名单时，名单不能包含保存人当前的 IP，否则保存后自己马上就访问不了。
// 取不到当前 IP 时无法比较，照常保存（取不到 IP 的请求也不会被名单拦下）。
func checkIPBlocklistSetting(ctx context.Context, in model.ConfigUpdateInput) error {
	value, ok := in.Values[IPBlocklistKey]
	if !ok {
		return nil
	}
	list, err := ipallowlist.Parse(value)
	if err != nil {
		return err
	}
	if clientIP := bizctx.ClientIP(ctx); list.Contains(clientIP) {
		return inputerror.Invalid("config.ip_blocklist_contains_current", i18n.Params{"ip": clientIP})
	}
	return nil
}

// ClearAdminIPAllowlistTx 清空租户的后台登录 IP 白名单（恢复默认，不限制），返回原来是否设了名单。
// 用于平台重置租户管理员密码时帮租户解除自锁：租户管理员换了网络、名单又设错时，自己已经进不了后台。清空写一条配置变更记录。
func (s *Service) ClearAdminIPAllowlistTx(ctx context.Context, tx gdb.TX, tenant string) (bool, error) {
	if strings.TrimSpace(s.RuntimeStringForTenantTx(ctx, tx, tenant, AdminIPAllowlistKey, "")) == "" {
		return false, nil
	}
	if err := recordConfigChangesTx(ctx, tx, tenant, model.ConfigUpdateInput{Reset: []string{AdminIPAllowlistKey}}); err != nil {
		return false, err
	}
	if _, err := dao.SysConfig.Ctx(ctx).TX(tx).Unscoped().Where(do.SysConfig{TenantId: tenant, Key: AdminIPAllowlistKey}).Delete(); err != nil {
		return false, err
	}
	return true, nil
}
