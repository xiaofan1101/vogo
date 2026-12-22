package access

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
)

// 「真正拥有」一个菜单：它在此刻生效的角色（启用且在有效期内）里，菜单本身和所有上级都启用。鉴权读取按钮权限码
// （GetAccessCodes、HasAnyAccessCode）和操作人「已拥有」的判断（改权限标识、启停和移动菜单）共用这里的定义。
// 授予上限是另一种口径：按整个菜单计算，不看菜单状态（见 ActorGrantableMenusTx）。

// menuAncestorsEnabledCondition 要求菜单的上级页面和目录都启用：停用页面后，下面按钮的接口权限一并失效。
// tree_path 形如 0/200/206/，依次记录全部上级菜单。
const menuAncestorsEnabledCondition = "NOT EXISTS (SELECT 1 FROM admin_menu ancestor WHERE ancestor.tenant_id = m.tenant_id " +
	"AND ancestor.deleted_at IS NULL AND ancestor.status <> 1 AND ('/' || m.tree_path) LIKE '%/' || ancestor.id || '/%')"

// effectiveMenuModel 生效的菜单（别名 m）：菜单本身和所有上级都启用。
func effectiveMenuModel(menus *gdb.Model, tenantId string) *gdb.Model {
	return menus.As("m").Where("m.tenant_id", tenantId).Where("m.status", consts.StatusEnabled).Where(menuAncestorsEnabledCondition)
}

// effectiveRoleMenuModel roleIds 持有的生效菜单；roleIds 应是 UserEffectiveRolesTx 读出的此刻生效的角色。
func effectiveRoleMenuModel(menus *gdb.Model, tenantId string, roleIds []int64) *gdb.Model {
	return effectiveMenuModel(menus, tenantId).
		InnerJoin("admin_role_menu rm", "rm.menu_id = m.id AND rm.deleted_at IS NULL").
		Where("rm.tenant_id", tenantId).
		WhereIn("rm.role_id", roleIds)
}

// effectiveButtonCodesModel 在生效菜单里取按钮的权限码：只有按钮的标识参与鉴权。
func effectiveButtonCodesModel(model *gdb.Model) *gdb.Model {
	return model.Where("m.type", MenuTypeButton).Where("m.auth_code <> ''").Fields("DISTINCT m.auth_code")
}

// UserEffectiveRolesTx 返回账号此刻生效的角色；持有平台超级管理员角色时 unrestricted 为 true，不受菜单和按钮限制。
func UserEffectiveRolesTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) (roleIds []int64, unrestricted bool, err error) {
	if roleIds, err = RoleIdsForUserTx(ctx, tx, tenantId, userId); err != nil {
		return nil, false, err
	}
	codes, err := RoleCodesForIdsTx(ctx, tx, tenantId, roleIds)
	if err != nil {
		return nil, false, err
	}
	return roleIds, HasPlatformSuperRoleCode(tenantId, codes), nil
}

// UserHasAnyAccessCodeTx 账号是否真正拥有任一按钮权限码。
func UserHasAnyAccessCodeTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, codes []string) (bool, error) {
	roleIds, unrestricted, err := UserEffectiveRolesTx(ctx, tx, tenantId, userId)
	if err != nil || unrestricted || len(roleIds) == 0 || len(codes) == 0 {
		return unrestricted, err
	}
	values, err := effectiveButtonCodesModel(effectiveRoleMenuModel(dao.AdminMenu.Ctx(ctx).TX(tx), tenantId, roleIds)).
		WhereIn("m.auth_code", codes).Array()
	return len(values) > 0, err
}

// ActorEffectiveMenusTx 返回 menuIds 里操作人真正拥有的菜单；unrestricted 表示平台超级管理员，不受限。
func ActorEffectiveMenusTx(ctx context.Context, tx gdb.TX, tenantId string, menuIds []int64) (owned map[int64]bool, unrestricted bool, err error) {
	roleIds, unrestricted, err := UserEffectiveRolesTx(ctx, tx, tenantId, bizctx.UserID(ctx))
	if err != nil || unrestricted {
		return nil, unrestricted, err
	}
	owned = map[int64]bool{}
	if len(roleIds) == 0 || len(menuIds) == 0 {
		return owned, false, nil
	}
	values, err := effectiveRoleMenuModel(dao.AdminMenu.Ctx(ctx).TX(tx), tenantId, roleIds).
		WhereIn("m.id", menuIds).Fields("DISTINCT m.id").Array()
	if err != nil {
		return nil, false, err
	}
	for _, id := range gconv.Int64s(values) {
		owned[id] = true
	}
	return owned, false, nil
}

// EffectiveMenuIdsTx 返回 menuIds 里此刻生效的菜单。
func EffectiveMenuIdsTx(ctx context.Context, tx gdb.TX, tenantId string, menuIds []int64) (map[int64]bool, error) {
	effective := map[int64]bool{}
	if len(menuIds) == 0 {
		return effective, nil
	}
	values, err := effectiveMenuModel(dao.AdminMenu.Ctx(ctx).TX(tx), tenantId).WhereIn("m.id", menuIds).Fields("m.id").Array()
	if err != nil {
		return nil, err
	}
	for _, id := range gconv.Int64s(values) {
		effective[id] = true
	}
	return effective, nil
}

// UsersWithRolesOrButtonsTx 与 RoleIdsForUserTx 和 UserHasAnyAccessCodeTx 共用有效授权口径。
// 先找出拥有任一目标按钮的角色，再一次返回全部匹配账号，避免逐个账号查询。
func UsersWithRolesOrButtonsTx(ctx context.Context, tx gdb.TX, tenant string, builtins, codes []string) ([]int64, error) {
	ids, err := UsersWithRolesOrButtonsModel(ctx, tx, tenant, builtins, codes).OrderAsc("ur.user_id").Array()
	return gconv.Int64s(ids), err
}

// UsersWithRolesOrButtonsModel 是 UsersWithRolesOrButtonsTx 的查询（只选一列 ur.user_id），给要在数据库里按权限筛账号的调用方
// 当子查询用，不用先把全部账号取出来。
func UsersWithRolesOrButtonsModel(ctx context.Context, tx gdb.TX, tenant string, builtins, codes []string) *gdb.Model {
	const rolesWithButton = `SELECT rm.role_id FROM admin_role_menu rm
 JOIN admin_menu m ON m.id=rm.menu_id AND m.tenant_id=rm.tenant_id
 WHERE rm.tenant_id=? AND rm.deleted_at IS NULL AND m.deleted_at IS NULL
 AND m.status=1 AND m.type=? AND m.auth_code IN (?) AND ` + menuAncestorsEnabledCondition
	return effectiveUserRoleModel(dao.AdminRole.Ctx(ctx).TX(tx), tenant).
		InnerJoin("admin_user u", "u.id=ur.user_id AND u.tenant_id=ur.tenant_id AND u.deleted_at IS NULL").
		Where("((r.is_builtin AND r.code IN (?)) OR r.id IN ("+rolesWithButton+"))", builtins, tenant, MenuTypeButton, codes).
		Fields("DISTINCT ur.user_id")
}
