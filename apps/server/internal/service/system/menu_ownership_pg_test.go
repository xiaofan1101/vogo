package system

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
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// insertOwnershipMenu 在平台租户插入一个菜单并授给 holders 这些角色；pid 为 0 时是顶级菜单。
func insertOwnershipMenu(ctx context.Context, tx gdb.TX, pid int64, menuType int, authCode string, holders ...int64) (int64, error) {
	id := utility.GenID()
	level, treePath := 1, "0/"
	if pid > 0 {
		level, treePath = 2, fmt.Sprintf("0/%d/", pid)
	}
	menu := do.AdminMenu{Id: id, TenantId: consts.DefaultTenantId, Pid: pid, Level: level, TreePath: treePath, Name: fmt.Sprintf("Ownership%d", id),
		Title: "菜单归属回归", Type: menuType, AuthCode: authCode, Status: consts.StatusEnabled}
	if menuType != menuTypeButton {
		menu.Path = fmt.Sprintf("/ownership-%d", id)
	}
	if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Data(menu).Insert(); err != nil {
		return 0, err
	}
	for _, role := range holders {
		if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{Id: utility.GenID(), TenantId: consts.DefaultTenantId, RoleId: role, MenuId: id}).Insert(); err != nil {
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
	ownCode := fmt.Sprintf("test:menu-own:%d", utility.GenID())
	if err := bizfixture.SetActorPermissions(ctx, tx, f, DataScopeAll, []string{"system:menu:edit", ownCode}); err != nil {
		return mf, err
	}
	var err error
	if mf.actorRole, err = actorRoleID(ctx, tx, f); err != nil {
		return mf, err
	}
	own, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Type: menuTypeButton, AuthCode: ownCode}).Fields("id").Value()
	if err != nil {
		return mf, err
	}
	mf.own = own.Int64()
	mf.victim, err = insertOwnershipMenu(ctx, tx, 0, menuTypeButton, fmt.Sprintf("test:menu-victim:%d", utility.GenID()), f.Role)
	return mf, err
}

// editOwnershipMenu 编辑菜单，未改动的部分按原样提交。
func editOwnershipMenu(ctx context.Context, tx gdb.TX, id int64, change func(*model.MenuEditInput)) error {
	menu, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Id: id}).Fields("pid,name,title,path,type,auth_code,status").One()
	if err != nil {
		return err
	}
	req := &model.MenuEditInput{Id: id, Pid: menu["pid"].Int64(), Name: menu["name"].String(), Title: menu["title"].String(), Path: menu["path"].String(),
		Type: menu["type"].Int(), AuthCode: menu["auth_code"].String(), Status: menu["status"].Int()}
	change(req)
	return Menu().Edit(ctx, req)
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
			return Menu().Delete(ctx, []int64{mf.victim})
		}},
		{"disable a menu the operator lacks", "自己没有的菜单", func(ctx context.Context, _ gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			return Menu().SetStatus(ctx, []int64{mf.victim}, consts.StatusDisabled)
		}},
		{"disable an owned page whose button the operator lacks", "自己没有的菜单", func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, mf menuOwnershipFixture) error {
			page, err := insertOwnershipMenu(ctx, tx, 0, menuTypeMenu, "", mf.actorRole, f.Role)
			if err != nil {
				return err
			}
			if _, err := insertOwnershipMenu(ctx, tx, page, menuTypeButton, fmt.Sprintf("test:menu-child:%d", utility.GenID()), f.Role); err != nil {
				return err
			}
			return editOwnershipMenu(ctx, tx, page, func(req *model.MenuEditInput) { req.Status = consts.StatusDisabled })
		}},
		{"change the type of a menu the operator lacks", "自己没有的菜单", func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			return editOwnershipMenu(ctx, tx, mf.victim, func(req *model.MenuEditInput) {
				req.Type = menuTypeMenu
				req.Path = fmt.Sprintf("/ownership-page-%d", utility.GenID())
			})
		}},
		{"turn an owned page into a button with the same code", "自己没有的权限", func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			page, err := insertOwnershipMenu(ctx, tx, 0, menuTypeMenu, fmt.Sprintf("test:menu-page:%d", utility.GenID()), mf.actorRole)
			if err != nil {
				return err
			}
			return editOwnershipMenu(ctx, tx, page, func(req *model.MenuEditInput) {
				req.Type = menuTypeButton
				req.Path = ""
			})
		}},
		{"take a code the operator holds only on a page", "自己没有的权限", func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			code := fmt.Sprintf("test:menu-page:%d", utility.GenID())
			if _, err := insertOwnershipMenu(ctx, tx, 0, menuTypeMenu, code, mf.actorRole); err != nil {
				return err
			}
			return editOwnershipMenu(ctx, tx, mf.own, func(req *model.MenuEditInput) { req.AuthCode = code })
		}},
		{"take a code the operator holds only on a disabled button", "自己没有的权限", func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			code := fmt.Sprintf("test:menu-disabled:%d", utility.GenID())
			disabled, err := insertOwnershipMenu(ctx, tx, 0, menuTypeButton, code, mf.actorRole)
			if err != nil {
				return err
			}
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Id: disabled}).Data(do.AdminMenu{Status: consts.StatusDisabled}).Update(); err != nil {
				return err
			}
			// 按钮标识在按钮之间唯一：先把停用的按钮改成页面，再把自己的按钮改成这个标识。
			if err := editOwnershipMenu(ctx, tx, disabled, func(req *model.MenuEditInput) {
				req.Type = menuTypeMenu
				req.Path = fmt.Sprintf("/ownership-page-%d", utility.GenID())
			}); err != nil {
				return err
			}
			return editOwnershipMenu(ctx, tx, mf.own, func(req *model.MenuEditInput) { req.AuthCode = code })
		}},
		// 菜单只在所有上级都启用时生效：把别人的菜单挪到一个停用的目录下，等于停用它。
		{"move a menu the operator lacks under a disabled directory", "自己没有的菜单", func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture, mf menuOwnershipFixture) error {
			directory, err := insertOwnershipMenu(ctx, tx, 0, menuTypeDirectory, "", mf.actorRole)
			if err != nil {
				return err
			}
			if _, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: consts.DefaultTenantId, Id: directory}).Data(do.AdminMenu{Status: consts.StatusDisabled}).Update(); err != nil {
				return err
			}
			return editOwnershipMenu(ctx, tx, mf.victim, func(req *model.MenuEditInput) { req.Pid = directory })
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
		if err := Menu().SetStatus(ctx, []int64{mf.own}, consts.StatusDisabled); err != nil {
			return fmt.Errorf("disabling an owned button must be allowed, got %v", err)
		}
		if err := Menu().Delete(ctx, []int64{mf.own}); err != nil {
			return fmt.Errorf("deleting an owned button must be allowed, got %v", err)
		}
		super, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: consts.DefaultTenantId, Code: consts.RoleCodePlatformSuperAdmin}).Fields("id").Value()
		if err != nil {
			return err
		}
		if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{Id: utility.GenID(), TenantId: consts.DefaultTenantId, UserId: f.Actor, RoleId: super.Int64()}).Insert(); err != nil {
			return err
		}
		if err := Menu().Delete(ctx, []int64{mf.victim}); err != nil {
			return fmt.Errorf("the platform super administrator must delete any menu, got %v", err)
		}
		return nil
	})
}
