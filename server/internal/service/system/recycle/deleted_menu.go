package recycle

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/service/system/menuseed"
)

// Restoring a tenant's old template menu must not undo a package downgrade.
// Custom tenant menus retain the same rules as ordinary menu editing.
func validateDeletedMenuPackageTx(ctx context.Context, tx gdb.TX, row gdb.Record) error {
	if bizctx.TenantID(ctx) == consts.DefaultTenantId {
		return nil
	}
	tenant, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).
		Where(do.Tenant{Id: bizctx.TenantID(ctx)}).Fields("package_id").LockUpdate().One()
	if err != nil {
		return err
	}
	if tenant.IsEmpty() {
		return inputerror.Invalid("recycle.tenant_unavailable")
	}
	var packageIDs []int64
	if id := tenant["package_id"].String(); id != "" {
		pkg, err := pgmodel.PublicTX(ctx, tx, dao.TenantPackage).Where(do.TenantPackage{Id: id, Status: 1}).Fields("menu_ids").LockUpdate().One()
		if err != nil {
			return err
		}
		if pkg.IsEmpty() {
			return inputerror.Invalid("recycle.plan_unavailable")
		}
		if err := json.Unmarshal([]byte(pkg["menu_ids"].String()), &packageIDs); err != nil {
			return inputerror.Invalid("recycle.current_plan_menus_invalid")
		}
	}
	var templates []menuseed.TenantMenuSeedRow
	readComplete := errors.New("rollback template read scope")
	// The only cross-tenant read is the fixed platform menu template. Rolling
	// back this savepoint also restores the caller's RLS and schema context.
	err = tx.Transaction(ctx, func(ctx context.Context, nested gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, nested, consts.DefaultTenantId); err != nil {
			return err
		}
		if err := dao.AdminMenu.Ctx(ctx).TX(nested).
			Where(do.AdminMenu{TenantId: consts.DefaultTenantId}).
			Fields("id,pid,name,path,auth_code").Scan(&templates); err != nil {
			return err
		}
		return readComplete
	})
	if !errors.Is(err, readComplete) {
		return err
	}
	allowed := menuseed.BuildTenantSeedMenuAllowSet(templates, packageIDs)
	key := menuseed.TenantMenuBusinessKey(menuseed.TenantMenuSeedRow{Name: row["name"].String(), Path: row["path"].String(), AuthCode: row["auth_code"].String()})
	for _, template := range templates {
		if menuseed.TenantMenuBusinessKey(template) == key && !allowed[template.Id] {
			return inputerror.Invalid("recycle.menu_outside_plan")
		}
	}
	return nil
}
