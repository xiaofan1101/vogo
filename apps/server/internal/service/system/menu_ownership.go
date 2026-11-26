package system

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/dao"
	"vogo/internal/model/do"
)

// 菜单是所有持有它的角色共享的授权单元。删除、启停、移动、改类型会改变每个持有者的权限：失去权限的账号可能因此落进
// 操作人的授予上限，变成「可管理」后被重置密码接管；改标识、改成按钮则等于把新的按钮权限授给所有持有者。
// 所以这些改动要求操作人自己拥有该菜单（平台超级管理员除外），新出现的按钮标识按授出权限检查。

// menuSubtreeIdsTx 返回菜单及其全部下级：上级停用后下级按钮不再生效，启停一个菜单同时改变整棵子树。
func menuSubtreeIdsTx(ctx context.Context, tx gdb.TX, tenantId string, menu menuMutationState) ([]int64, error) {
	values, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId}).
		Where("tree_path LIKE ?", fmt.Sprintf("%s%d/%%", menu.TreePath, menu.Id)).Fields("id").Array()
	if err != nil {
		return nil, err
	}
	return append([]int64{menu.Id}, gconv.Int64s(values)...), nil
}

// ensureMenuMutationOwnedTx 改类型、改标识、启停或移动已有菜单时，操作人必须拥有它；启停和移动还要拥有全部下级：
// 菜单只在所有上级都启用时生效，挪到停用的目录下（或从停用的目录下挪出）等于停用（或启用）整棵子树。
func ensureMenuMutationOwnedTx(ctx context.Context, tx gdb.TX, tenantId string, current menuMutationState, pid int64, menuType int, authCode string, status int) error {
	if pid == current.Pid && menuType == current.Type && authCode == current.AuthCode && status == current.Status {
		return nil
	}
	menuIds := []int64{current.Id}
	if status != current.Status || pid != current.Pid {
		var err error
		if menuIds, err = menuSubtreeIdsTx(ctx, tx, tenantId, current); err != nil {
			return err
		}
	}
	return ensureMenusManageableTx(ctx, tx, tenantId, menuIds)
}

// menuEditGrantsAuthCode 编辑后菜单的标识是否作为新的权限授给持有者：改了标识，或者改成了按钮（只有按钮的标识参与鉴权）。
func menuEditGrantsAuthCode(current menuMutationState, menuType int, authCode string) bool {
	if authCode == "" {
		return false
	}
	return authCode != current.AuthCode || menuType == menuTypeButton && current.Type != menuTypeButton
}
