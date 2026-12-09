package devtool

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/dao"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/service/devtool/generator"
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
		if again, err := ensureGeneratedMenuTx(ctx, tx, tenantID, 0, data, menuID); err != nil || again != menuID {
			return fmt.Errorf("regenerating with the recorded menu returned %d, %v; want %d", again, err, menuID)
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
