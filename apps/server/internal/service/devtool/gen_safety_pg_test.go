package devtool

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// 生成菜单只能更新这份配置自己登记过的菜单：已被其他菜单占用的名称、路由或权限码一律拒绝，不能借生成改写、移动或重新启用平台菜单；
// 上级菜单不能是按钮。
func TestGeneratedMenuNeverRewritesOtherMenusPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	rollback := errors.New("rollback generated-menu fixtures")
	err := tenancy.Service().WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		data := generator.TplData{EntityName: "ScanFixture", ModulePath: "tests", ShortTable: "scan_fixture", Resource: "tests:scan-fixture", Options: map[string]interface{}{}}
		other, button := snowflake.GenID(), snowflake.GenID()
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: other, TenantId: tenantID, Name: "HandwrittenPage", Title: "手写页面", Path: "/tests/scan_fixture", Type: 2, Status: 2}).Insert(); err != nil {
			return err
		}
		if _, err := ensureGeneratedMenuTx(ctx, tx, tenantID, 0, data, 0); err == nil {
			return errors.New("a handwritten menu with the same route was taken over")
		}
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{Id: other, TenantId: tenantID}).Data(do.AdminMenu{Path: "/tests/other"}).Update(); err != nil {
			return err
		}
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(do.AdminMenu{Id: button, TenantId: tenantID, Pid: other, Name: "HandwrittenList", Title: "手写按钮", Type: 3, AuthCode: "tests:scan-fixture:list", Status: 2}).Insert(); err != nil {
			return err
		}
		if _, err := ensureGeneratedMenuTx(ctx, tx, tenantID, 0, data, 0); err == nil {
			return errors.New("a handwritten button with the same permission code was taken over")
		}
		status, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{Id: button, TenantId: tenantID}).Value("status")
		if err != nil || status.Int() != 2 {
			return fmt.Errorf("the handwritten button status is %d after a denied generation (err=%v)", status.Int(), err)
		}
		if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{Id: button, TenantId: tenantID}).Data(do.AdminMenu{AuthCode: "tests:other:list"}).Update(); err != nil {
			return err
		}
		underButton := data
		underButton.Options = map[string]interface{}{"menu": map[string]interface{}{"pid": fmt.Sprint(button)}}
		if _, err := ensureGeneratedMenuTx(ctx, tx, tenantID, 0, underButton, 0); err == nil {
			return errors.New("a generated menu was placed under a button")
		}
		menuID, err := ensureGeneratedMenuTx(ctx, tx, tenantID, 0, data, 0)
		if err != nil {
			return err
		}
		// 菜单管理已调整过页面和按钮的位置，再次生成只能更新定义。
		group := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantID}).
			Where("id = ? OR pid = ?", menuID, menuID)
		if _, err := group.Data(do.AdminMenu{Sort: 42}).Update(); err != nil {
			return err
		}
		if again, err := ensureGeneratedMenuTx(ctx, tx, tenantID, 0, data, menuID); err != nil || again != menuID {
			return fmt.Errorf("regenerating with the recorded menu returned %d, %v; want %d", again, err, menuID)
		}
		if changed, err := group.WhereNot("sort", 42).Count(); err != nil || changed != 0 {
			return fmt.Errorf("regeneration overwrote %d manually ordered entries: %v", changed, err)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
}

// 可视化建表不能和 public、pg_catalog 里的关系同名：请求事务的 search_path 是“shared, public”，同名表会遮蔽平台表。
func TestVisualTableNamesCannotShadowPlatformTablesPostgres(t *testing.T) {
	pgtest.NewTenant(t)
	for _, name := range []string{"tenant_package", "tenant", "pg_class"} {
		if err := ensureVisualTableNameAvailable(context.Background(), name); err == nil {
			t.Errorf("visual table name %q shadows a platform relation but was accepted", name)
		}
	}
	if err := ensureVisualTableNameAvailable(context.Background(), fmt.Sprintf("biz_sample_%d", snowflake.GenID())); err != nil {
		t.Fatalf("an unused name was rejected: %v", err)
	}
}

// 执行生成的提示只带仓库内的相对路径，不能带出服务端源码的绝对路径。
func TestExecuteErrorsDoNotExposeAbsolutePathsPostgres(t *testing.T) {
	pgtest.NewTenant(t)
	if !strings.Contains(missingDAOError("biz_sample").Error(), "apps/server/internal/dao/biz_sample.go") ||
		strings.Contains(missingDAOError("biz_sample").Error(), generatorServerRoot()) {
		t.Fatalf("missing DAO error = %q, want a repository-relative path", missingDAOError("biz_sample").Error())
	}
}

// 生成的菜单和按钮自动授给本租户的超级管理员角色（只有平台租户有这个角色，初始化 SQL 的约束也只允许平台有），别的角色
// 不授；重新生成时按 (角色, 菜单) 去重，不重复授权。防的是平台超级管理员生成完模块后看不到新菜单，或重复生成后授权行
// 越积越多。
func TestGeneratedMenuIsGrantedToTheSuperAdminRoleOncePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		super, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Code: consts.RoleCodePlatformSuperAdmin}).Value("id")
		if err != nil || super.Int64() == 0 {
			return fmt.Errorf("the platform tenant needs its superadmin role (err=%v)", err)
		}
		suffix := snowflake.GenID()
		data := generator.TplData{EntityName: fmt.Sprintf("GrantFixture%d", suffix), ModulePath: "tests", ShortTable: fmt.Sprintf("grant_fixture_%d", suffix),
			Resource: fmt.Sprintf("tests:grant-fixture-%d", suffix)}
		var menuID int64
		for range 2 {
			if menuID, err = ensureGeneratedMenuTx(ctx, tx, consts.DefaultTenantId, f.Actor, data, menuID); err != nil {
				return err
			}
		}
		values, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId}).Where("id = ? OR pid = ?", menuID, menuID).Fields("id").Array()
		if err != nil {
			return err
		}
		menus := make([]int64, 0, len(values))
		for _, value := range values {
			menus = append(menus, value.Int64())
		}
		grants := func(role int64) (total, distinct int, err error) {
			row, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Where(do.AdminRoleMenu{TenantId: consts.DefaultTenantId, RoleId: role}).WhereIn("menu_id", menus).
				Fields("COUNT(*) AS total, COUNT(DISTINCT menu_id) AS distinct_menus").One()
			return row["total"].Int(), row["distinct_menus"].Int(), err
		}
		total, distinct, err := grants(super.Int64())
		if err != nil {
			return err
		}
		if len(menus) != 8 || total != len(menus) || distinct != len(menus) {
			return fmt.Errorf("the superadmin role has %d grants (%d distinct) for %d generated menus, want one grant per menu and button", total, distinct, len(menus))
		}
		if others, _, err := grants(f.Role); err != nil || others != 0 {
			return fmt.Errorf("another role received %d generated menu grants (err=%v)", others, err)
		}
		return nil
	})
}
