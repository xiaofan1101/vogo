package menu

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// insertOwnershipMenu 在平台租户插入一个菜单并授给 holders 这些角色；pid 为 0 时是顶级菜单。
func insertOwnershipMenu(ctx context.Context, tx gdb.TX, pid int64, menuType int, authCode string, holders ...int64) (int64, error) {
	id := snowflake.GenID()
	level, treePath := 1, "0/"
	if pid > 0 {
		level, treePath = 2, fmt.Sprintf("0/%d/", pid)
	}
	menu := do.AdminMenu{Id: id, TenantId: consts.DefaultTenantId, Pid: pid, Level: level, TreePath: treePath, Name: fmt.Sprintf("Ownership%d", id),
		Title: "菜单归属回归", Type: menuType, AuthCode: authCode, Status: consts.StatusEnabled}
	if menuType != systemaccess.MenuTypeButton {
		menu.Path = fmt.Sprintf("/ownership-%d", id)
	}
	if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(menu).Insert(); err != nil {
		return 0, err
	}
	for _, role := range holders {
		if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, RoleId: role, MenuId: id}).Insert(); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// menuOwnershipFixture 平台租户里的非超级管理员操作人：own 是操作人自己的按钮；victim 只授给 f.Role（f.User 持有），
// 操作人没有它。
type menuOwnershipFixture struct {
	actorRole, own, victim int64
}

func setupMenuOwnershipFixture(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (menuOwnershipFixture, error) {
	var mf menuOwnershipFixture
	ownCode := fmt.Sprintf("test:menu-own:%d", snowflake.GenID())
	if err := bizfixture.SetActorPermissions(ctx, tx, f, systemaccess.DataScopeAll, []string{"system:menu:edit", ownCode}); err != nil {
		return mf, err
	}
	var err error
	if mf.actorRole, err = bizfixture.ActorRoleID(ctx, tx, f); err != nil {
		return mf, err
	}
	own, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Type: systemaccess.MenuTypeButton, AuthCode: ownCode}).Fields("id").Value()
	if err != nil {
		return mf, err
	}
	mf.own = own.Int64()
	mf.victim, err = insertOwnershipMenu(ctx, tx, 0, systemaccess.MenuTypeButton, fmt.Sprintf("test:menu-victim:%d", snowflake.GenID()), f.Role)
	return mf, err
}

// editOwnershipMenu 编辑菜单，未改动的部分按原样提交。
func editOwnershipMenu(ctx context.Context, tx gdb.TX, id int64, change func(*model.MenuCreateInput)) error {
	menu, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Id: id}).Fields("pid,name,title,path,type,auth_code,status").One()
	if err != nil {
		return err
	}
	req := &model.MenuUpdateInput{Id: id, MenuCreateInput: model.MenuCreateInput{Pid: menu["pid"].Int64(), Name: menu["name"].String(), Title: menu["title"].String(), Path: menu["path"].String(), Type: menu["type"].Int(), AuthCode: menu["auth_code"].String(), Status: menu["status"].Int()}}
	change(&req.MenuCreateInput)
	return New().Update(ctx, req)
}

// 菜单是所有持有它的角色共享的：删除、停用、改类型会让持有者失去权限，原来超出操作人的账号就变成「可管理」，
// 再重置密码就能接管；把页面改成按钮、把标识改成只在页面上出现的标识，等于授出操作人自己没有的按钮权限。
// 只有平台租户能管理菜单，夹具在平台租户里构造；每种操作单独一个夹具事务。
func TestMenuMutationsRequireTheOperatorToOwnTheMenuPostgres(t *testing.T) {
	cases := []struct {
		name   string
		reason string
		action func(context.Context, gdb.TX, bizfixture.Fixture, menuOwnershipFixture) error
	}{
		{"delete a menu the operator lacks", "自己没有的菜单", func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			return New().Delete(ctx, []int64{mf.victim})
		}},
		{"disable a menu the operator lacks", "自己没有的菜单", func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			return New().SetStatus(ctx, []int64{mf.victim}, consts.StatusDisabled)
		}},
		{"disable an owned page whose button the operator lacks", "自己没有的菜单", func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, mf menuOwnershipFixture) error {
			page, err := insertOwnershipMenu(ctx, tx, 0, menuTypeMenu, "", mf.actorRole, f.Role)
			if err != nil {
				return err
			}
			if _, err := insertOwnershipMenu(ctx, tx, page, systemaccess.MenuTypeButton, fmt.Sprintf("test:menu-child:%d", snowflake.GenID()), f.Role); err != nil {
				return err
			}
			return editOwnershipMenu(ctx, tx, page, func(req *model.MenuCreateInput) { req.Status = consts.StatusDisabled })
		}},
		{"change the type of a menu the operator lacks", "自己没有的菜单", func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			return editOwnershipMenu(ctx, tx, mf.victim, func(req *model.MenuCreateInput) {
				req.Type = menuTypeMenu
				req.Path = fmt.Sprintf("/ownership-page-%d", snowflake.GenID())
			})
		}},
		{"turn an owned page into a button with the same code", "自己没有的权限", func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			page, err := insertOwnershipMenu(ctx, tx, 0, menuTypeMenu, fmt.Sprintf("test:menu-page:%d", snowflake.GenID()), mf.actorRole)
			if err != nil {
				return err
			}
			return editOwnershipMenu(ctx, tx, page, func(req *model.MenuCreateInput) {
				req.Type = systemaccess.MenuTypeButton
				req.Path = ""
			})
		}},
		{"take a code the operator holds only on a page", "自己没有的权限", func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			code := fmt.Sprintf("test:menu-page:%d", snowflake.GenID())
			if _, err := insertOwnershipMenu(ctx, tx, 0, menuTypeMenu, code, mf.actorRole); err != nil {
				return err
			}
			return editOwnershipMenu(ctx, tx, mf.own, func(req *model.MenuCreateInput) { req.AuthCode = code })
		}},
		{"take a code the operator holds only on a disabled button", "自己没有的权限", func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			code := fmt.Sprintf("test:menu-disabled:%d", snowflake.GenID())
			disabled, err := insertOwnershipMenu(ctx, tx, 0, systemaccess.MenuTypeButton, code, mf.actorRole)
			if err != nil {
				return err
			}
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Id: disabled}).Data(do.AdminMenu{Status: consts.StatusDisabled}).Update(); err != nil {
				return err
			}
			// 按钮标识在按钮之间唯一：先把停用的按钮改成页面，再把自己的按钮改成这个标识。
			if err := editOwnershipMenu(ctx, tx, disabled, func(req *model.MenuCreateInput) {
				req.Type = menuTypeMenu
				req.Path = fmt.Sprintf("/ownership-page-%d", snowflake.GenID())
			}); err != nil {
				return err
			}
			return editOwnershipMenu(ctx, tx, mf.own, func(req *model.MenuCreateInput) { req.AuthCode = code })
		}},
		// 菜单只在所有上级都启用时生效：把别人的菜单挪到一个停用的目录下，等于停用它。
		{"move a menu the operator lacks under a disabled directory", "自己没有的菜单", func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			directory, err := insertOwnershipMenu(ctx, tx, 0, MenuTypeDirectory, "", mf.actorRole)
			if err != nil {
				return err
			}
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Id: directory}).Data(do.AdminMenu{Status: consts.StatusDisabled}).Update(); err != nil {
				return err
			}
			return editOwnershipMenu(ctx, tx, mf.victim, func(req *model.MenuCreateInput) { req.Pid = directory })
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				mf, err := setupMenuOwnershipFixture(ctx, tx, f)
				if err != nil {
					return err
				}
				if err := tc.action(ctx, tx, f, mf); err == nil || !strings.Contains(err.Error(), tc.reason) {
					return fmt.Errorf("%s must be rejected, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
	// 操作人自己拥有的菜单照常停用、删除；平台超级管理员不受菜单归属约束。
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		mf, err := setupMenuOwnershipFixture(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := New().SetStatus(ctx, []int64{mf.own}, consts.StatusDisabled); err != nil {
			return fmt.Errorf("disabling an owned button must be allowed, got %v", err)
		}
		if err := New().Delete(ctx, []int64{mf.own}); err != nil {
			return fmt.Errorf("deleting an owned button must be allowed, got %v", err)
		}
		super, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Code: consts.RoleCodePlatformSuperAdmin}).Fields("id").Value()
		if err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: super.Int64()}).Insert(); err != nil {
			return err
		}
		if err := New().Delete(ctx, []int64{mf.victim}); err != nil {
			return fmt.Errorf("the platform super administrator must delete any menu, got %v", err)
		}
		return nil
	})
}

// setOwnershipMenuStatus 直接改菜单状态，构造已停用的菜单。
func setOwnershipMenuStatus(ctx context.Context, tx gdb.TX, id int64, status int) error {
	_, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Id: id}).Data(do.AdminMenu{Status: status}).Update()
	return err
}

// 「已拥有」只认真正生效的菜单：操作人角色里的菜单本身和所有上级都启用。已停用（或挂在停用目录下）的菜单此刻谁都没有，
// 重新启用、挪出停用目录会让所有持有它的角色（包括操作人自己）重新得到它，所以被角色持有时操作人不能自己处理；
// 改权限标识时，挂在停用页面下的按钮上的标识也不算操作人拥有。每种操作单独一个夹具事务。
func TestMenuChangesThatTakeEffectRequireAnEffectiveMenuPostgres(t *testing.T) {
	cases := []struct {
		name   string
		action func(context.Context, gdb.TX, bizfixture.Fixture, menuOwnershipFixture) error
	}{
		{"enable a disabled button the operator holds", func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, mf menuOwnershipFixture) error {
			button, err := insertOwnershipMenu(ctx, tx, 0, systemaccess.MenuTypeButton, fmt.Sprintf("test:menu-dormant:%d", snowflake.GenID()), mf.actorRole, f.Role)
			if err != nil {
				return err
			}
			if err := setOwnershipMenuStatus(ctx, tx, button, consts.StatusDisabled); err != nil {
				return err
			}
			return New().SetStatus(ctx, []int64{button}, consts.StatusEnabled)
		}},
		{"enable a disabled directory together with its disabled button", func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, mf menuOwnershipFixture) error {
			directory, err := insertOwnershipMenu(ctx, tx, 0, MenuTypeDirectory, "", mf.actorRole, f.Role)
			if err != nil {
				return err
			}
			button, err := insertOwnershipMenu(ctx, tx, directory, systemaccess.MenuTypeButton, fmt.Sprintf("test:menu-dormant:%d", snowflake.GenID()), mf.actorRole, f.Role)
			if err != nil {
				return err
			}
			for _, id := range []int64{directory, button} {
				if err := setOwnershipMenuStatus(ctx, tx, id, consts.StatusDisabled); err != nil {
					return err
				}
			}
			return New().SetStatus(ctx, []int64{directory, button}, consts.StatusEnabled)
		}},
		{"move an owned button out of a disabled directory", func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, mf menuOwnershipFixture) error {
			directory, err := insertOwnershipMenu(ctx, tx, 0, MenuTypeDirectory, "", mf.actorRole, f.Role)
			if err != nil {
				return err
			}
			if err := setOwnershipMenuStatus(ctx, tx, directory, consts.StatusDisabled); err != nil {
				return err
			}
			button, err := insertOwnershipMenu(ctx, tx, directory, systemaccess.MenuTypeButton, fmt.Sprintf("test:menu-dormant:%d", snowflake.GenID()), mf.actorRole, f.Role)
			if err != nil {
				return err
			}
			return editOwnershipMenu(ctx, tx, button, func(req *model.MenuCreateInput) { req.Pid = 0 })
		}},
		{"take a code held on a button under a disabled page", func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			page, err := insertOwnershipMenu(ctx, tx, 0, menuTypeMenu, "", mf.actorRole)
			if err != nil {
				return err
			}
			if err := setOwnershipMenuStatus(ctx, tx, page, consts.StatusDisabled); err != nil {
				return err
			}
			code := fmt.Sprintf("test:menu-dormant:%d", snowflake.GenID())
			if _, err := insertOwnershipMenu(ctx, tx, page, systemaccess.MenuTypeButton, code, mf.actorRole); err != nil {
				return err
			}
			// 按钮标识在按钮之间唯一，改标识的接口没法直接复现；这里直接检查改标识时用的授出判断。
			return systemguard.EnsureAuthCodeGrantableTx(ctx, tx, consts.DefaultTenantId, code)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
				mf, err := setupMenuOwnershipFixture(ctx, tx, f)
				if err != nil {
					return err
				}
				if err := tc.action(ctx, tx, f, mf); err == nil || !strings.Contains(err.Error(), "自己没有") {
					return fmt.Errorf("%s must be rejected, got %v", tc.name, err)
				}
				return nil
			})
		})
	}
	// 停用、移动自己真正拥有的菜单照常允许。
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		mf, err := setupMenuOwnershipFixture(ctx, tx, f)
		if err != nil {
			return err
		}
		page, err := insertOwnershipMenu(ctx, tx, 0, menuTypeMenu, "", mf.actorRole, f.Role)
		if err != nil {
			return err
		}
		button, err := insertOwnershipMenu(ctx, tx, page, systemaccess.MenuTypeButton, fmt.Sprintf("test:menu-owned:%d", snowflake.GenID()), mf.actorRole, f.Role)
		if err != nil {
			return err
		}
		directory, err := insertOwnershipMenu(ctx, tx, 0, MenuTypeDirectory, "", mf.actorRole)
		if err != nil {
			return err
		}
		if err := editOwnershipMenu(ctx, tx, button, func(req *model.MenuCreateInput) { req.Pid = directory }); err != nil {
			return fmt.Errorf("moving an owned button between enabled parents must be allowed, got %v", err)
		}
		if err := New().SetStatus(ctx, []int64{directory}, consts.StatusDisabled); err != nil {
			return fmt.Errorf("disabling an owned directory must be allowed, got %v", err)
		}
		if err := New().SetStatus(ctx, []int64{page}, consts.StatusDisabled); err != nil {
			return fmt.Errorf("disabling an owned page must be allowed, got %v", err)
		}
		return nil
	})
}

// 非平台超级管理员新建的菜单不授给任何角色：没有角色持有时，改动它不会让任何角色得到或失去权限，创建者可以照常编辑、
// 启停、移动和删除，也不挡住启停它所在的已拥有页面。别人的角色持有、操作人自己没有的菜单仍然拒绝。
func TestOperatorsManageTheMenusTheyCreatedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		mf, err := setupMenuOwnershipFixture(ctx, tx, f)
		if err != nil {
			return err
		}
		page, err := insertOwnershipMenu(ctx, tx, 0, menuTypeMenu, "", mf.actorRole)
		if err != nil {
			return err
		}
		code := fmt.Sprintf("test:menu-created:%d", snowflake.GenID())
		name := fmt.Sprintf("Created%d", snowflake.GenID())
		if err := New().Create(ctx, &model.MenuCreateInput{Pid: page, Name: name, Title: "新建按钮", Type: systemaccess.MenuTypeButton, AuthCode: code, Status: consts.StatusEnabled}); err != nil {
			return err
		}
		created, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Name: name}).Fields("id").Value()
		if err != nil {
			return err
		}
		button := created.Int64()
		steps := []struct {
			name string
			run  func() error
		}{
			{"disable the created button", func() error { return New().SetStatus(ctx, []int64{button}, consts.StatusDisabled) }},
			{"enable the created button", func() error { return New().SetStatus(ctx, []int64{button}, consts.StatusEnabled) }},
			{"disable the owned page above the created button", func() error { return New().SetStatus(ctx, []int64{page}, consts.StatusDisabled) }},
			{"move the created button to the top level", func() error {
				return editOwnershipMenu(ctx, tx, button, func(req *model.MenuCreateInput) { req.Pid = 0 })
			}},
			{"retitle the created button", func() error {
				return editOwnershipMenu(ctx, tx, button, func(req *model.MenuCreateInput) { req.Title = "改名后的按钮" })
			}},
			{"delete the created button", func() error { return New().Delete(ctx, []int64{button}) }},
		}
		for _, step := range steps {
			if err := step.run(); err != nil {
				return fmt.Errorf("%s must be allowed, got %v", step.name, err)
			}
		}
		// 没有角色持有、但不是操作人新建的菜单（如回收站这类内置按钮）只有平台超级管理员能用，仍然不能动。
		builtin, err := insertOwnershipMenu(ctx, tx, 0, systemaccess.MenuTypeButton, fmt.Sprintf("test:menu-builtin:%d", snowflake.GenID()))
		if err != nil {
			return err
		}
		if err := New().SetStatus(ctx, []int64{builtin}, consts.StatusDisabled); err == nil || !strings.Contains(err.Error(), "自己没有的菜单") {
			return fmt.Errorf("an unheld menu created by someone else must stay protected, got %v", err)
		}
		if err := New().Delete(ctx, []int64{mf.victim}); err == nil || !strings.Contains(err.Error(), "自己没有的菜单") {
			return fmt.Errorf("a menu held by another role must stay protected, got %v", err)
		}
		return nil
	})
}

// 被角色持有的菜单停用后，“真正拥有”的口径里谁都没有它；若只有平台超级管理员能重新启用，非平台租户里就没有任何人能恢复，
// 误停一个菜单只能改库。内置管理员是租户内的最高授权人，可以重新启用或挪出停用目录；普通操作人仍按“真正拥有”拒绝。
func TestBuiltinAdminsReEnableHeldMenusPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		mf, err := setupMenuOwnershipFixture(ctx, tx, f)
		if err != nil {
			return err
		}
		adminRoles, err := systemguard.BuiltinRoleIdsByCodeTx(ctx, tx, consts.DefaultTenantId, []string{consts.RoleCodePlatformAdmin})
		if err != nil || len(adminRoles) != 1 {
			return fmt.Errorf("builtin platform admin role must exist, got %v %v", adminRoles, err)
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: adminRoles[0]}).Insert(); err != nil {
			return err
		}
		directory, err := insertOwnershipMenu(ctx, tx, 0, MenuTypeDirectory, "", mf.actorRole, f.Role)
		if err != nil {
			return err
		}
		button, err := insertOwnershipMenu(ctx, tx, directory, systemaccess.MenuTypeButton, fmt.Sprintf("test:menu-revive:%d", snowflake.GenID()), mf.actorRole, f.Role)
		if err != nil {
			return err
		}
		for _, id := range []int64{directory, button} {
			if err := setOwnershipMenuStatus(ctx, tx, id, consts.StatusDisabled); err != nil {
				return err
			}
		}
		if err := New().SetStatus(ctx, []int64{directory, button}, consts.StatusEnabled); err != nil {
			return fmt.Errorf("a builtin admin must be able to re-enable held menus, got %v", err)
		}
		return nil
	})
}
