package system

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/security/ipallowlist"
	"vogo/internal/security/safelog"
	systemconfig "vogo/internal/service/system/config"
)

// AdminIPAllowedTx 判断这个 IP 能否登录和使用该租户的后台（security.login.adminIpAllowlist）。名单为空时不限制；
// 存的名单解析失败（例如数据被直接改坏）时按拒绝处理，不能因为配置坏了就放开限制。
func AdminIPAllowedTx(ctx context.Context, tx gdb.TX, tenantId, ip string) bool {
	text := systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, tenantId, systemconfig.AdminIPAllowlistKey, "")
	list, err := ipallowlist.Parse(text)
	if err != nil {
		g.Log().Warningf(ctx, "后台登录 IP 白名单无法解析，按拒绝处理 tenant=%s error=%s", tenantId, safelog.DiagnosticError(err))
		return false
	}
	return list.Allows(ip)
}

// adminIPNotAllowedLoginError 是名单外的 IP 登录后台时的错误，在核对密码之前返回，不能用来试密码。
func adminIPNotAllowedLoginError() error {
	return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), AdminIPNotAllowedMessage)
}

// AdminIPNotAllowedMessage 是名单外的 IP 登录或使用后台时的提示；登录日志也记这句话，不计入登录失败次数。
const AdminIPNotAllowedMessage = "当前 IP 不在后台登录 IP 白名单内，请在允许的网络下登录"
