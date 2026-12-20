package tenant

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/service/system/menuseed"
	tenantbackup "vogo/internal/service/tenant/backup"
)

func init() {
	tenantbackup.RegisterRestoredMenuSync(tenantPackageSvc.prepareRestoredMenuSync)
}

// prepareRestoredMenuSync 在恢复事务外读取租户的套餐和平台菜单模板（过滤平台专属子树），
// 返回在恢复事务内执行的完整同步：补齐套餐内的菜单，删除套餐外的模板菜单及其授权。
func (s *TenantPackageService) prepareRestoredMenuSync(ctx context.Context, tenantId, packageId string) (func(context.Context, gdb.TX) error, error) {
	if err := ensureTenantPackageAssignable(ctx, packageId, false); err != nil {
		return nil, inputerror.Invalid("tenant.restore_package_missing")
	}
	packageMenuIds, err := s.tenantSvc.getPackageMenuIds(ctx, packageId)
	if err != nil {
		return nil, err
	}
	defaultMenus, err := s.tenantSvc.getDefaultMenuSeedRows(ctx)
	if err != nil {
		return nil, err
	}
	allowed := menuseed.BuildTenantSeedMenuAllowSet(defaultMenus, packageMenuIds)
	actor := bizctx.UserID(ctx)
	return func(ctx context.Context, tx gdb.TX) error {
		return s.syncTenantMenusTx(ctx, tx, tenantId, allowed, defaultMenus, true, actor)
	}, nil
}

var tenantPackageSvc = NewTenantPackageService()
