package tenant

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 停用套餐前要确认没有启用中的租户还在用它：批量停用时只要有一个套餐被启用中的租户使用，整批都不停用；只被停用租户
// 使用的套餐可以停用；租户停用后它的套餐也能停用。防的是启用中的租户挂在停用的套餐上（续费、套餐页都按套餐状态判断）。
func TestDisablingAPackageInUseByAnEnabledTenantIsRefusedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		busy, idle := fmt.Sprintf("busy_%d", snowflake.GenID()), fmt.Sprintf("idle_%d", snowflake.GenID())
		tenants := map[string]string{}
		for packageID, tenantStatus := range map[string]int{busy: consts.TenantStatusEnabled, idle: consts.TenantStatusDisabled} {
			if _, err := dao.TenantPackage.Ctx(ctx).TX(tx).Data(do.TenantPackage{Id: packageID, Name: packageID, Code: packageID, Status: consts.StatusEnabled, CreatedBy: f.Actor}).Insert(); err != nil {
				return err
			}
			tenants[packageID] = fmt.Sprintf("pkg_status_%d", snowflake.GenID())
			if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Data(do.Tenant{Id: tenants[packageID], Name: "套餐状态", PackageId: packageID, Status: tenantStatus}).Insert(); err != nil {
				return err
			}
		}
		packageStatus := func(id string) (int, error) {
			value, err := pgmodel.PublicTX(ctx, tx, dao.TenantPackage).Where(do.TenantPackage{Id: id}).Value("status")
			return value.Int(), err
		}

		if err := bizfixture.ExpectClientError(NewTenantPackageService().SetStatus(ctx, []string{busy, idle}, consts.StatusDisabled), "tenant.package_has_enabled_tenants"); err != nil {
			return fmt.Errorf("disabling a batch that includes a package in use: %w", err)
		}
		for _, id := range []string{busy, idle} {
			if status, err := packageStatus(id); err != nil || status != consts.StatusEnabled {
				return fmt.Errorf("a refused batch changed package %s to status %d (err=%v)", id, status, err)
			}
		}
		if err := NewTenantPackageService().SetStatus(ctx, []string{idle}, consts.StatusDisabled); err != nil {
			return fmt.Errorf("a package used only by a disabled tenant must be disabled: %w", err)
		}
		if _, err := pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenants[busy]}).Data(do.Tenant{Status: consts.TenantStatusDisabled}).Update(); err != nil {
			return err
		}
		if err := NewTenantPackageService().SetStatus(ctx, []string{busy}, consts.StatusDisabled); err != nil {
			return fmt.Errorf("the package must be disabled once its tenant is disabled: %w", err)
		}
		for _, id := range []string{busy, idle} {
			if status, err := packageStatus(id); err != nil || status != consts.StatusDisabled {
				return fmt.Errorf("package %s status = %d (err=%v), want disabled", id, status, err)
			}
		}
		return nil
	})
}

// 套餐加了菜单后同步：用这个套餐的租户补上新菜单（连同缺的上级目录和页面），新菜单授给租户的管理员角色；再同步一次
// 不重复添加。防的是套餐升级后租户看不到新功能，或管理员有菜单却没有授权。
func TestPackageSyncAddsNewMenusToTenantsAndTheirAdminsPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := platformAdminContext()
	tenantID := newPackagedTenant(t, ctx, "pkgsync")
	pkg, err := g.DB().GetOne(ctx, "SELECT p.id, p.name, p.code FROM public.tenant_package p JOIN public.tenant t ON t.package_id = p.id WHERE t.id=$1", tenantID)
	if err != nil {
		t.Fatal(err)
	}
	const roleList = 2020
	roleMenus := func() (menus, granted int) {
		t.Helper()
		row, err := g.DB().GetOne(ctx, `SELECT COUNT(DISTINCT m.id) AS menus, COUNT(rm.id) AS granted
			FROM shared.admin_menu m
			LEFT JOIN shared.admin_role r ON r.tenant_id = m.tenant_id AND r.code = $2 AND r.deleted_at IS NULL
			LEFT JOIN shared.admin_role_menu rm ON rm.tenant_id = m.tenant_id AND rm.menu_id = m.id AND rm.role_id = r.id AND rm.deleted_at IS NULL
			WHERE m.tenant_id = $1 AND m.auth_code = 'system:role:list' AND m.deleted_at IS NULL`, tenantID, consts.RoleCodeTenantAdmin)
		if err != nil {
			t.Fatal(err)
		}
		return row["menus"].Int(), row["granted"].Int()
	}
	if menus, _ := roleMenus(); menus != 0 {
		t.Fatalf("the tenant already has the role list before the package grows: %d", menus)
	}
	if err := NewTenantPackageService().Update(ctx, &model.TenantPackageUpdateInput{Id: pkg["id"].String(), TenantPackageCreateInput: model.TenantPackageCreateInput{Name: pkg["name"].String(), Code: pkg["code"].String(), MenuIds: []int64{restoreTestMenuID, roleList}, Status: 1}}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := NewTenantPackageService().Sync(ctx, &model.TenantPackageSyncInput{Id: pkg["id"].String()}); err != nil {
			t.Fatal(err)
		}
		if menus, granted := roleMenus(); menus != 1 || granted != 1 {
			t.Fatalf("after syncing the grown package the tenant has %d role-list menus with %d admin grants, want exactly one of each", menus, granted)
		}
	}
	parents, err := g.DB().GetValue(ctx, `SELECT COUNT(*) FROM shared.admin_menu c JOIN shared.admin_menu p ON p.tenant_id = c.tenant_id AND p.id = c.pid AND p.deleted_at IS NULL
		WHERE c.tenant_id = $1 AND c.auth_code = 'system:role:list' AND c.deleted_at IS NULL`, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if parents.Int() != 1 {
		t.Fatal("the synced role-list button must hang under the tenant's own role page")
	}
}
