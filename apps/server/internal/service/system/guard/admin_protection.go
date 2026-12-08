package guard

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/identityaccess"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemopenapi "vogo/internal/service/system/openapi"
	"vogo/utility/batchids"
)

// 平台管理员、租户管理员的账号和角色只能由持有内置管理员角色的人管理；平台超级管理员另由
// validatePlatformSuperAdminMutationActorTx 做更严格的保护。授予角色或给角色添加菜单时，
// 新增的菜单和按钮权限不能超出操作人自己的有效权限。

var builtinAdminRoleCodes = []string{consts.RoleCodePlatformSuperAdmin, consts.RoleCodePlatformAdmin, consts.RoleCodeTenantAdmin}

var protectedAdminRoleCodes = []string{consts.RoleCodePlatformAdmin, consts.RoleCodeTenantAdmin}

func BuiltinRoleIdsByCodeTx(ctx context.Context, tx gdb.TX, tenantId string, codes []string) ([]int64, error) {
	values, err := dao.AdminRole.Ctx(ctx).TX(tx).
		Where(do.AdminRole{TenantId: tenantId}).
		Where("is_builtin", true).
		WhereIn("code", codes).
		Fields("id").
		Array()
	if err != nil {
		return nil, err
	}
	return gconv.Int64s(values), nil
}

func intersectsInt64s(values, targets []int64) bool {
	for _, value := range values {
		if batchids.Contains(targets, value) {
			return true
		}
	}
	return false
}

// builtinAdminManageOnlyKey 是只有内置管理员能管理管理员账号或角色的提示编码，EnsureAccountWithinActorScopeTx 据此原样返回。
const builtinAdminManageOnlyKey = "role.builtin_admin_manage_only"

// EnsureBuiltinAdminRolesManageableTx 涉及平台管理员或租户管理员角色时，操作人必须持有生效的内置管理员角色。
func EnsureBuiltinAdminRolesManageableTx(ctx context.Context, tx gdb.TX, tenantId string, actorId int64, roleIds []int64) error {
	if len(roleIds) == 0 {
		return nil
	}
	protected, err := BuiltinRoleIdsByCodeTx(ctx, tx, tenantId, protectedAdminRoleCodes)
	if err != nil {
		return err
	}
	if !intersectsInt64s(roleIds, protected) {
		return nil
	}
	actorRoles, err := systemaccess.RoleIdsForUserTx(ctx, tx, tenantId, actorId)
	if err != nil {
		return err
	}
	adminRoles, err := BuiltinRoleIdsByCodeTx(ctx, tx, tenantId, builtinAdminRoleCodes)
	if err != nil {
		return err
	}
	if intersectsInt64s(actorRoles, adminRoles) {
		return nil
	}
	return inputerror.New(consts.CodeNoPermission, builtinAdminManageOnlyKey)
}

// EnsureOwnAdminRoleKeptTx 不能移除自己最后一个内置管理员角色：租户里没有平台超级管理员兜底，
// 移除后可能再也没人能管理这个租户。
func EnsureOwnAdminRoleKeptTx(ctx context.Context, tx gdb.TX, tenantId string, targetId int64, current, next []int64) error {
	if targetId != bizctx.UserID(ctx) {
		return nil
	}
	adminRoles, err := BuiltinRoleIdsByCodeTx(ctx, tx, tenantId, builtinAdminRoleCodes)
	if err != nil {
		return err
	}
	if intersectsInt64s(current, adminRoles) && !intersectsInt64s(next, adminRoles) {
		return inputerror.Invalid("role.own_admin_role_removal_denied")
	}
	return nil
}

// TenantAdminGuard 保证租户里始终留有有效的管理员。会让管理员减少的操作（编辑账号、移出角色成员、停用、锁定、删除账号）
// 在事务开头取租户级授权锁并记下当时的管理员人数，写入后再数一次：原来有、写入后一个不剩就拒绝并回滚。
// 两个管理员同时移除对方时，后取到锁的一方读到前一方已提交的结果，不会都通过检查。
// 此刻有效的和长期有效（没有到期时间）的分别计数：只看此刻会放过把最后一个长期管理员设成稍后到期。
type TenantAdminGuard struct {
	tenantId string
	before   tenantAdminCounts
}

type tenantAdminCounts struct {
	effective int
	lasting   int
}

// LockTenantGrantTx 取租户级授权锁，事务结束时释放。会减少管理员的路径，以及会改变账号有效角色集合的路径
// （编辑账号角色，加入、移出角色成员，编辑、停用、删除角色）都先取它，再读写任何账号和角色：这些路径都要读成员
// 改动前后的字段权限做放宽检查，不串行时两个各自通过检查的改动合起来会放宽同一个成员。
// 必须在事务开头、任何行锁（含 LockPlatformSuperAdminRoleTx）之前调用，避免与只取行锁的路径形成等待环。
func LockTenantGrantTx(ctx context.Context, tx gdb.TX, tenantId string) error {
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", TenantGrantLockKey(tenantId))
	return err
}

func TenantGrantLockKey(tenantId string) string {
	return tenantId + ":grant"
}

func GuardTenantAdminsTx(ctx context.Context, tx gdb.TX, tenantId string) (TenantAdminGuard, error) {
	if err := LockTenantGrantTx(ctx, tx, tenantId); err != nil {
		return TenantAdminGuard{}, err
	}
	before, err := countTenantAdminsTx(ctx, tx, tenantId)
	if err != nil {
		return TenantAdminGuard{}, err
	}
	return TenantAdminGuard{tenantId: tenantId, before: before}, nil
}

// EnsureRemainTx 在写入之后调用；没取锁的零值不做检查。
func (g TenantAdminGuard) EnsureRemainTx(ctx context.Context, tx gdb.TX) error {
	if g.before.effective == 0 && g.before.lasting == 0 {
		return nil
	}
	after, err := countTenantAdminsTx(ctx, tx, g.tenantId)
	if err != nil {
		return err
	}
	if (g.before.effective > 0 && after.effective == 0) || (g.before.lasting > 0 && after.lasting == 0) {
		return inputerror.New(consts.CodeNoPermission, "user.tenant_admin_keep_one")
	}
	return nil
}

// countTenantAdminsTx 数持有内置管理员角色、且启用、在有效期内、未被锁定的账号，以及其中没有到期时间的账号；
// 内置角色本身必须永久启用，身份源映射不授予内置角色，只看手工授予的关联。
func countTenantAdminsTx(ctx context.Context, tx gdb.TX, tenantId string) (tenantAdminCounts, error) {
	adminRoles, err := BuiltinRoleIdsByCodeTx(ctx, tx, tenantId, builtinAdminRoleCodes)
	if err != nil || len(adminRoles) == 0 {
		return tenantAdminCounts{}, err
	}
	holders := dao.AdminUserRole.Ctx(ctx).TX(tx).Fields("user_id").Where(do.AdminUserRole{TenantId: tenantId}).WhereIn("role_id", adminRoles)
	effective := dao.AdminUser.Ctx(ctx).TX(tx).
		Where(do.AdminUser{TenantId: tenantId, Status: consts.StatusEnabled}).
		WhereIn("id", holders).
		Where("(valid_from IS NULL OR valid_from <= NOW())").
		Where("(valid_until IS NULL OR valid_until >= NOW())").
		Where("(locked_until IS NULL OR locked_until <= NOW())")
	var counts tenantAdminCounts
	if counts.effective, err = effective.Clone().Count(); err != nil {
		return tenantAdminCounts{}, err
	}
	if counts.lasting, err = effective.Clone().WhereNull("valid_until").Count(); err != nil {
		return tenantAdminCounts{}, err
	}
	return counts, nil
}

// EnsureOwnDeptChangeAllowedTx 数据范围按自己的部门计算，范围受限时改自己的部门可能把自己移出范围、再也改不回来。
func EnsureOwnDeptChangeAllowedTx(ctx context.Context, tx gdb.TX, targetId int64) error {
	if targetId != bizctx.UserID(ctx) {
		return nil
	}
	scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil || scope.Scope == systemaccess.DataScopeAll {
		return err
	}
	return inputerror.Invalid("user.own_dept_change_denied")
}

// EnsureAccountManageableTx 管理已有账号前检查目标不是操作人无权管理的内置管理员；数据范围由调用方检查。
// 返回目标是否持有平台超级管理员角色，供调用方继续做最后一个超级管理员的保护。
func EnsureAccountManageableTx(ctx context.Context, tx gdb.TX, tenantId string, actorId, superRoleId, targetId int64) (bool, error) {
	hasSuperRole, err := systemaccess.UserHasPlatformSuperAdminRoleTx(ctx, tx, tenantId, targetId, superRoleId)
	if err != nil {
		return false, err
	}
	if err = validatePlatformSuperAdminMutationActorTx(ctx, tx, tenantId, actorId, superRoleId, hasSuperRole); err != nil {
		return false, err
	}
	return hasSuperRole, EnsureAccountWithinActorScopeTx(ctx, tx, tenantId, targetId)
}

// EnsureAccountWithinActorScopeTx 目标账号的角色必须是操作人能授予的：内置管理员角色只能由内置管理员管理，
// 菜单和数据范围不能超出操作人；所有生效角色合并后的字段权限不能宽于操作人，已停用、已过期的角色按整个角色计入；
// 账号自己的补充部门连同下级也要在操作人范围内。
// 否则重置密码、编辑或锁定后登录这个账号，就能拿到超出自己的权限。
func EnsureAccountWithinActorScopeTx(ctx context.Context, tx gdb.TX, tenantId string, targetId int64) error {
	// 身份源映射授予的角色同样生效，一并计入。
	roleIds, err := tx.Model(identityaccess.Roles+" ur").Ctx(ctx).Unscoped().
		Where("ur.tenant_id", tenantId).Where("ur.user_id", targetId).Fields("ur.role_id").Array()
	if err != nil {
		return err
	}
	err = ensureRoleAccessGrantableTx(ctx, tx, tenantId, gconv.Int64s(roleIds))
	if err == nil {
		deptIds, deptErr := dao.AdminUserDataScope.Ctx(ctx).TX(tx).Where(do.AdminUserDataScope{TenantId: tenantId, UserId: targetId}).Fields("dept_id").Array()
		if deptErr != nil {
			return deptErr
		}
		err = systemaccess.EnsureDeptScopeGrantAssignable(ctx, gconv.Int64s(deptIds))
	}
	if err == nil {
		ceiling, ceilingErr := actorFieldCeilingTx(ctx, tx, tenantId)
		if ceilingErr != nil {
			return ceilingErr
		}
		err = ensureManagedAccountFieldsWithinCeilingTx(ctx, tx, tenantId, ceiling, []int64{targetId})
	}
	if err == nil || gerror.Code(err).Code() != consts.CodeNoPermission {
		return err
	}
	if message, ok := inputerror.Message(err); ok && message.Key == builtinAdminManageOnlyKey {
		return err
	}
	return inputerror.New(consts.CodeNoPermission, "user.beyond_actor_scope")
}

// EnsureUserExistsTx 只确认账号在当前租户存在，不暴露其他信息。
func EnsureUserExistsTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) error {
	value, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantId, Id: userId}).Fields("id").Value()
	if err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if value.Int64() == 0 {
		return inputerror.New(consts.CodeUserNotFound, "user.not_found")
	}
	return nil
}

// ActorGrantableMenusTx 操作人的菜单授予上限：此刻生效的角色持有的菜单，按整个菜单计算、不看菜单状态（停用的菜单
// 以后可能被启用，授出它不超过操作人）。unrestricted 表示平台超级管理员，不受限。「真正拥有」见 ActorEffectiveMenusTx。
func ActorGrantableMenusTx(ctx context.Context, tx gdb.TX, tenantId string) (owned map[int64]bool, unrestricted bool, err error) {
	actorRoles, unrestricted, err := systemaccess.UserEffectiveRolesTx(ctx, tx, tenantId, bizctx.UserID(ctx))
	if err != nil || unrestricted {
		return nil, unrestricted, err
	}
	menuIds, err := roleMenuIdsTx(ctx, tx, tenantId, actorRoles)
	if err != nil {
		return nil, false, err
	}
	owned = make(map[int64]bool, len(menuIds))
	for _, id := range menuIds {
		owned[id] = true
	}
	return owned, false, nil
}

// EnsureMenusGrantableTx 新授出的菜单和按钮必须在操作人的授予上限之内；平台超级管理员不受限。
func EnsureMenusGrantableTx(ctx context.Context, tx gdb.TX, tenantId string, menuIds []int64) error {
	missing, err := menusOutsideGrantCeilingTx(ctx, tx, tenantId, menuIds)
	if err != nil || len(missing) == 0 {
		return err
	}
	return inputerror.New(consts.CodeNoPermission, "menu.grant_beyond_own")
}

// EnsureMenusManageableTx 删除、启停、移动、改类型或改标识会改变所有持有这些菜单的角色：持有者失去菜单后可能落进操作人的
// 授予上限而变成「可管理」，所以菜单要在操作人的授予上限内（与授予同一口径）。没有任何角色持有、由操作人自己新建的菜单除外：
// 改动它不会让任何角色得到或失去权限。启停和移动另外要求生效状态变化的菜单是操作人真正拥有的（见 menuEffectSnapshot）。
// 平台超级管理员不受限。
func EnsureMenusManageableTx(ctx context.Context, tx gdb.TX, tenantId string, menuIds []int64) error {
	missing, err := menusOutsideGrantCeilingTx(ctx, tx, tenantId, menuIds)
	if err != nil || len(missing) == 0 {
		return err
	}
	exempt, err := ActorUnheldMenusTx(ctx, tx, tenantId, missing)
	if err != nil {
		return err
	}
	for _, menuId := range missing {
		if !exempt[menuId] {
			return inputerror.New(consts.CodeNoPermission, "menu.change_beyond_own")
		}
	}
	return nil
}

// menusOutsideGrantCeilingTx 返回不在操作人授予上限内的菜单；平台超级管理员不受限，返回空。
func menusOutsideGrantCeilingTx(ctx context.Context, tx gdb.TX, tenantId string, menuIds []int64) ([]int64, error) {
	menuIds = batchids.UniqueInt64s(menuIds)
	if len(menuIds) == 0 {
		return nil, nil
	}
	owned, unrestricted, err := ActorGrantableMenusTx(ctx, tx, tenantId)
	if err != nil || unrestricted {
		return nil, err
	}
	missing := make([]int64, 0, len(menuIds))
	for _, menuId := range menuIds {
		if !owned[menuId] {
			missing = append(missing, menuId)
		}
	}
	return missing, nil
}

// ActorUnheldMenusTx 返回 menuIds 里没有任何角色持有、且由操作人自己新建的菜单。平台超级管理员不靠角色关系就能看到
// 所有按钮，所以没人持有的内置按钮（如回收站按钮）仍只有平台超级管理员能用，不能让其他人随意停用或删除。
func ActorUnheldMenusTx(ctx context.Context, tx gdb.TX, tenantId string, menuIds []int64) (map[int64]bool, error) {
	unheld := map[int64]bool{}
	if len(menuIds) == 0 {
		return unheld, nil
	}
	values, err := dao.AdminMenu.Ctx(ctx).TX(tx).As("m").
		Where("m.tenant_id", tenantId).WhereIn("m.id", menuIds).Where("m.created_by", bizctx.UserID(ctx)).
		Where("NOT EXISTS (SELECT 1 FROM admin_role_menu rm WHERE rm.tenant_id = m.tenant_id AND rm.menu_id = m.id AND rm.deleted_at IS NULL)").
		Fields("m.id").Array()
	if err != nil {
		return nil, err
	}
	for _, id := range gconv.Int64s(values) {
		unheld[id] = true
	}
	return unheld, nil
}

// EnsureAuthCodeGrantableTx 修改已有菜单的权限标识、把菜单改成按钮，等同于把这个标识的权限授给持有这个菜单的角色，
// 所以操作人必须真正拥有这个标识：它在操作人生效角色的按钮上，按钮本身和所有上级都启用，与鉴权同一个定义。
// 页面、目录上的标识和已停用（或上级已停用）的按钮上的标识都不算。平台超级管理员不受限。
func EnsureAuthCodeGrantableTx(ctx context.Context, tx gdb.TX, tenantId, authCode string) error {
	allowed, err := systemaccess.UserHasAnyAccessCodeTx(ctx, tx, tenantId, bizctx.UserID(ctx), []string{authCode})
	if err != nil || allowed {
		return err
	}
	return inputerror.New(consts.CodeNoPermission, "menu.auth_code_beyond_own")
}

// roleMenuIdsTx 读取角色当前的菜单。
func roleMenuIdsTx(ctx context.Context, tx gdb.TX, tenantId string, roleIds []int64) ([]int64, error) {
	if len(roleIds) == 0 {
		return nil, nil
	}
	values, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).
		Where(do.AdminRoleMenu{TenantId: tenantId}).
		WhereIn("role_id", roleIds).
		Fields("menu_id").
		Array()
	if err != nil {
		return nil, err
	}
	return gconv.Int64s(values), nil
}

// ValidateRoleRestoreGrantsTx 回收站恢复角色会让成员重新得到它的字段权限、让绑定它的 Token 重新得到开放 API 能力，
// 与重新启用角色一样按授予上限检查；菜单和数据范围由调用方检查。
func ValidateRoleRestoreGrantsTx(ctx context.Context, tx gdb.TX, fieldPermissions, apiPermissions []string) error {
	if err := EnsureRoleFieldsWithinActorTx(ctx, tx, bizctx.TenantID(ctx), fieldPermissions); err != nil {
		return err
	}
	return systemopenapi.EnsureOpenAPICodesGrantable(ctx, apiPermissions)
}

// ValidateRoleGrantRestoreTx 回收站恢复账号与角色的关联等同于重新授予角色，按授予角色的规则检查：
// 账号要在操作人的数据范围内，角色不能超出操作人。
func ValidateRoleGrantRestoreTx(ctx context.Context, tx gdb.TX, userId, roleId int64) error {
	tenantId := bizctx.TenantID(ctx)
	if err := systemaccess.CheckUserDataScopeAccessTx(ctx, tx, userId); err != nil {
		return err
	}
	superRoleId, err := LockPlatformSuperAdminRoleTx(ctx, tx, tenantId)
	if err != nil {
		return err
	}
	if err = validatePlatformSuperAdminMutationActorTx(ctx, tx, tenantId, bizctx.UserID(ctx), superRoleId, roleId == superRoleId && superRoleId > 0); err != nil {
		return err
	}
	return EnsureRolesGrantableTx(ctx, tx, tenantId, []int64{roleId})
}

// ValidateMenuGrantRestoreTx 回收站恢复角色的菜单等同于重新给角色添加菜单。
func ValidateMenuGrantRestoreTx(ctx context.Context, tx gdb.TX, menuIds []int64) error {
	return EnsureMenusGrantableTx(ctx, tx, bizctx.TenantID(ctx), menuIds)
}

// TenantAdminUserIdsTx 返回租户里持有内置管理员角色、启用且在有效期内的账号，用于给租户管理员发系统通知。
func TenantAdminUserIdsTx(ctx context.Context, tx gdb.TX, tenantId string) ([]int64, error) {
	adminRoles, err := BuiltinRoleIdsByCodeTx(ctx, tx, tenantId, builtinAdminRoleCodes)
	if err != nil || len(adminRoles) == 0 {
		return nil, err
	}
	holders := dao.AdminUserRole.Ctx(ctx).TX(tx).Fields("user_id").Where(do.AdminUserRole{TenantId: tenantId}).WhereIn("role_id", adminRoles)
	values, err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("id").
		Where(do.AdminUser{TenantId: tenantId, Status: consts.StatusEnabled}).
		WhereIn("id", holders).
		Where("(valid_from IS NULL OR valid_from <= NOW())").
		Where("(valid_until IS NULL OR valid_until >= NOW())").
		OrderAsc("id").Array()
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		ids = append(ids, value.Int64())
	}
	return ids, nil
}
