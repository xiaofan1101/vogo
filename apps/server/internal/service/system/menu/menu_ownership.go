package menu

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/inputerror"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
)

// 菜单是所有持有它的角色共享的授权单元。删除、启停、移动、改类型会改变每个持有者的权限：失去权限的账号可能因此落进
// 操作人的授予上限，变成「可管理」后被重置密码接管；改标识、改成按钮则等于把新的按钮权限授给所有持有者。
// 所以这些改动要求菜单在操作人的授予上限内（平台超级管理员除外），新出现的按钮标识按授出权限检查；
// 启停和移动还会让菜单生效或失效，生效状态变化的菜单必须是操作人真正拥有的（见 menu_effective.go）。

// menuSubtreeIdsTx 返回菜单及其全部下级：上级停用后下级按钮不再生效，启停一个菜单同时改变整棵子树。
func menuSubtreeIdsTx(ctx context.Context, tx gdb.TX, tenantId string, menu menuMutationState) ([]int64, error) {
	values, err := dao.AdminMenu.Ctx(ctx).TX(tx).Where(do.AdminMenu{TenantId: tenantId}).
		Where("tree_path LIKE ?", fmt.Sprintf("%s%d/%%", menu.TreePath, menu.Id)).Fields("id").Array()
	if err != nil {
		return nil, err
	}
	return append([]int64{menu.Id}, gconv.Int64s(values)...), nil
}

// ensureMenuMutationOwnedTx 改类型、改标识、启停或移动已有菜单时，菜单要在操作人的授予上限内；启停和移动还涉及全部下级：
// 菜单只在所有上级都启用时生效，挪到停用的目录下（或从停用的目录下挪出）等于停用（或启用）整棵子树。
// 启停和移动返回写入前记下的生效状态，调用方写入后用它检查生效状态变化的菜单；其他改动返回 nil。
func ensureMenuMutationOwnedTx(ctx context.Context, tx gdb.TX, tenantId string, current menuMutationState, pid int64, menuType int, authCode string, status int) (*menuEffectSnapshot, error) {
	if pid == current.Pid && menuType == current.Type && authCode == current.AuthCode && status == current.Status {
		return nil, nil
	}
	if status == current.Status && pid == current.Pid {
		return nil, systemguard.EnsureMenusManageableTx(ctx, tx, tenantId, []int64{current.Id})
	}
	subtree, err := menuSubtreeIdsTx(ctx, tx, tenantId, current)
	if err != nil {
		return nil, err
	}
	if err := systemguard.EnsureMenusManageableTx(ctx, tx, tenantId, subtree); err != nil {
		return nil, err
	}
	return snapshotMenuEffectsTx(ctx, tx, tenantId, subtree)
}

// menuEffectSnapshot 启停、移动前记下子树里此刻生效的菜单和操作人真正拥有的菜单。写入后再读一次生效状态：
// 失效（停用、挪进停用目录）或生效（启用、挪出停用目录）的菜单，都必须是操作人改动前真正拥有的。改动前不生效的菜单
// 谁都没有真正拥有，所以被角色持有的菜单停用后，只能由内置管理员（平台超级管理员、平台管理员、租户管理员）重新启用：
// 他们是租户内的最高授权人，否则非平台租户里误停的菜单就没有人能恢复。没有角色持有、操作人自己新建的菜单不受限。
type menuEffectSnapshot struct {
	tenantId  string
	menuIds   []int64
	effective map[int64]bool
	owned     map[int64]bool
	unheld    map[int64]bool
}

// snapshotMenuEffectsTx 必须在写入前调用；平台超级管理员和内置管理员不受限，返回 nil。
func snapshotMenuEffectsTx(ctx context.Context, tx gdb.TX, tenantId string, menuIds []int64) (*menuEffectSnapshot, error) {
	owned, unrestricted, err := systemaccess.ActorEffectiveMenusTx(ctx, tx, tenantId, menuIds)
	if err != nil || unrestricted {
		return nil, err
	}
	builtinAdmin, err := systemguard.ActorIsBuiltinAdminTx(ctx, tx, tenantId)
	if err != nil || builtinAdmin {
		return nil, err
	}
	effective, err := systemaccess.EffectiveMenuIdsTx(ctx, tx, tenantId, menuIds)
	if err != nil {
		return nil, err
	}
	unheld, err := systemguard.ActorUnheldMenusTx(ctx, tx, tenantId, menuIds)
	if err != nil {
		return nil, err
	}
	return &menuEffectSnapshot{tenantId: tenantId, menuIds: menuIds, effective: effective, owned: owned, unheld: unheld}, nil
}

// ensureChangesOwnedTx 在写入后调用；nil 不做检查。
func (s *menuEffectSnapshot) ensureChangesOwnedTx(ctx context.Context, tx gdb.TX) error {
	if s == nil {
		return nil
	}
	after, err := systemaccess.EffectiveMenuIdsTx(ctx, tx, s.tenantId, s.menuIds)
	if err != nil {
		return err
	}
	for _, menuId := range s.menuIds {
		if after[menuId] == s.effective[menuId] || s.owned[menuId] || s.unheld[menuId] {
			continue
		}
		return inputerror.New(consts.CodeNoPermission, "menu.inactive_change_denied")
	}
	return nil
}

// menuEditGrantsAuthCode 编辑后菜单的标识是否作为新的权限授给持有者：改了标识，或者改成了按钮（只有按钮的标识参与鉴权）。
func menuEditGrantsAuthCode(current menuMutationState, menuType int, authCode string) bool {
	if authCode == "" {
		return false
	}
	return authCode != current.AuthCode || menuType == systemaccess.MenuTypeButton && current.Type != systemaccess.MenuTypeButton
}
