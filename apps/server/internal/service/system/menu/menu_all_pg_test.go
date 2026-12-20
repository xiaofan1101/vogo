package menu

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// findFrontendMenu 在前端菜单树里按 ID 找菜单，找不到返回 nil。
func findFrontendMenu(items []model.MenuItem, id int64) *model.MenuItem {
	for i := range items {
		if items[i].Id == id {
			return &items[i]
		}
		if found := findFrontendMenu(items[i].Children, id); found != nil {
			return found
		}
	}
	return nil
}

// 租户运营、平台配置、数据维护只决定展示顺序，六个页面仍直接挂在租户管理下。
func TestTenantNavigationPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, f bizfixture.Fixture) error {
		routes, err := New().GetAllMenus(ctx, f.Actor)
		if err != nil {
			return err
		}
		tenant := findFrontendMenu(routes, 400)
		if tenant == nil {
			return fmt.Errorf("missing tenant menu")
		}
		var paths []string
		for _, page := range tenant.Children {
			paths = append(paths, page.Path)
		}
		want := []string{
			"/tenant/list", "/tenant/package", "/tenant/commerce",
			"/tenant/payment-config", "/tenant/login-apps",
			"/tenant/backup",
		}
		if !slices.Equal(paths, want) {
			return fmt.Errorf("tenant navigation = %v, want %v", paths, want)
		}
		return nil
	})
}

// 会员管理的二级页面都可纳入租户套餐。「租户管理」下的「登录应用」和授权按钮只能由平台使用。
func TestMemberNavigationAndPackageScopePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		routes, err := New().GetAllMenus(ctx, f.Actor)
		if err != nil {
			return err
		}
		member, tenant := findFrontendMenu(routes, 600), findFrontendMenu(routes, 400)
		if member == nil || tenant == nil {
			return fmt.Errorf("missing member or tenant menu")
		}
		var paths []string
		var ids []int64
		for _, page := range member.Children {
			paths = append(paths, page.Path)
			ids = append(ids, page.Id)
		}
		want := []string{
			"/member/list", "/member/level", "/member/group",
			"/member/points-log", "/member/balance-log",
			"/member/checkin", "/member/notice",
			"/member/menu", "/member/auth", "/member/login-log",
		}
		if !slices.Equal(paths, want) {
			return fmt.Errorf("member navigation = %v, want %v", paths, want)
		}
		if err := systemaccess.EnsurePackageMenuIdsAssignableTx(ctx, tx, ids); err != nil {
			return err
		}
		apps := findFrontendMenu(tenant.Children, 2301)
		if apps == nil || apps.Pid != tenant.Id || apps.Path != "/tenant/login-apps" {
			return fmt.Errorf("expected a shared login apps page directly under tenant management")
		}
		for _, id := range []int64{apps.Id, 23016, 23017, 23018, 23019} {
			err := systemaccess.EnsurePackageMenuIdsAssignableTx(ctx, tx, []int64{id})
			if err := bizfixture.ExpectClientError(err, "menu.platform_permission_denied"); err != nil {
				return fmt.Errorf("shared login apps menu %d: %w", id, err)
			}
		}
		return nil
	})
}

// 平台超级管理员的动态路由取平台租户全部启用的菜单，不看角色授权：新加的菜单没授给任何角色也能看到；停用的菜单和
// 按钮不进路由。普通账号只看到角色授给它的菜单。防的是平台超级管理员看不到没授权的新菜单，或路由里混进按钮、停用菜单。
func TestPlatformSuperAdminRoutesIncludeEveryEnabledMenuPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		page, button, disabled := snowflake.GenID(), snowflake.GenID(), snowflake.GenID()
		rows := []do.AdminMenu{
			{Id: page, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("AllMenus%d", page), Title: "全量菜单", Path: fmt.Sprintf("/all-menus-%d", page), Type: 2, Status: 1, Level: 1, TreePath: "0/"},
			{Id: button, TenantId: consts.DefaultTenantId, Pid: page, Name: fmt.Sprintf("AllMenusList%d", button), Title: "全量按钮", Type: 3, AuthCode: fmt.Sprintf("all-menus:%d:list", button), Status: 1, Level: 2, TreePath: fmt.Sprintf("0/%d/", page)},
			{Id: disabled, TenantId: consts.DefaultTenantId, Name: fmt.Sprintf("AllMenusOff%d", disabled), Title: "停用菜单", Path: fmt.Sprintf("/all-menus-off-%d", disabled), Type: 2, Status: 2, Level: 1, TreePath: "0/"},
		}
		for _, row := range rows {
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(row).Insert(); err != nil {
				return err
			}
		}

		routes, err := New().GetAllMenus(ctx, f.Actor)
		if err != nil {
			return err
		}
		found := findFrontendMenu(routes, page)
		if found == nil {
			return fmt.Errorf("the platform superadmin does not see the enabled menu that no role was granted")
		}
		if len(found.Children) != 0 || findFrontendMenu(routes, button) != nil {
			return fmt.Errorf("a button became a route: %+v", found.Children)
		}
		if findFrontendMenu(routes, disabled) != nil {
			return fmt.Errorf("the disabled menu became a route")
		}

		userRoutes, err := New().GetAllMenus(ctx, f.User)
		if err != nil {
			return err
		}
		if findFrontendMenu(userRoutes, page) != nil {
			return fmt.Errorf("an ordinary account sees a menu none of its roles was granted")
		}
		return nil
	})
}
