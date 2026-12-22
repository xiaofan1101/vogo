package config

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model/do"
)

// AdminOriginTx 返回租户打开后台用的地址（不带结尾的 /）：先用系统配置里填的，没填时用租户的域名；都没有时返回空串，调用方不带链接。
func (s *Service) AdminOriginTx(ctx context.Context, tx gdb.TX, tenantId string) string {
	if origin, err := adminOriginFromValue(s.RuntimeStringForTenantTx(ctx, tx, tenantId, AdminOriginKey, "")); err == nil && origin != "" {
		return origin
	}
	domain, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenantId}).Fields("domain").Value()
	if err != nil {
		g.Log().Warningf(ctx, "读取租户域名失败 tenant=%s error=%s", tenantId, safelog.DiagnosticError(err))
		return ""
	}
	if domain.String() == "" {
		return ""
	}
	origin, err := adminOriginFromValue("https://" + domain.String())
	if err != nil {
		return ""
	}
	return origin
}
