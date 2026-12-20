package role

import (
	"context"
	"slices"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
	"vogo/internal/service/system/protection"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

// AddMembers 把用户加入角色；已是成员的用户保持不变。
func (s *Service) AddMembers(ctx context.Context, roleId int64, userIds []int64) error {
	return s.updateMembers(ctx, roleId, userIds, true)
}

// RemoveMembers 把用户移出角色；不是成员的用户保持不变。
func (s *Service) RemoveMembers(ctx context.Context, roleId int64, userIds []int64) error {
	return s.updateMembers(ctx, roleId, userIds, false)
}

// updateMembers 与用户编辑里的角色分配走同样的检查：数据范围与菜单授权上限、账号合并后的字段权限上限、
// 企业账号不能授予内置角色、内置管理员保护；成员变化的用户会重新登录获取权限。
func (s *Service) updateMembers(ctx context.Context, roleId int64, userIds []int64, add bool) error {
	userIds, err := batchids.NormalizeInt64(userIds)
	if err != nil {
		return err
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	changed := make([]int64, 0, len(userIds))
	err = protection.GrantChange(ctx, tenantId, !add, func(ctx context.Context, tx gdb.TX) error {
		// 加入、移出成员都会改变成员的有效角色集合，先取租户级授权锁，再读成员字段；
		// 移出还可能移除管理员角色，写入后确认还有管理员。
		var admins systemguard.TenantAdminGuard
		if add {
			if err := systemguard.LockTenantGrantTx(ctx, tx, tenantId); err != nil {
				return err
			}
		} else {
			var guardErr error
			if admins, guardErr = systemguard.GuardTenantAdminsTx(ctx, tx, tenantId); guardErr != nil {
				return guardErr
			}
		}
		if err := systemguard.EnsureTenantRoleIdsAssignable(ctx, tenantId, []int64{roleId}); err != nil {
			return err
		}
		if add {
			if err := systemguard.EnsureAddedRolesGrantableTx(ctx, tx, tenantId, []int64{roleId}); err != nil {
				return err
			}
		}
		superRoleId, err := systemguard.LockPlatformSuperAdminRole(ctx, tenantId)
		if err != nil {
			return err
		}
		// 加入或移出角色都会改变成员的字段权限：成员原来的字段权限和操作人的字段上限在写入前读取，写入后比较。
		fields, err := systemguard.SnapshotAccountFieldsTx(ctx, tx, tenantId, userIds)
		if err != nil {
			return err
		}
		member := roleMemberChange{tenantId: tenantId, actor: requestContext.UserID, superRoleId: superRoleId, roleId: roleId, add: add}
		for _, userId := range userIds {
			done, err := member.applyTx(ctx, tx, userId)
			if err != nil {
				return err
			}
			if done {
				changed = append(changed, userId)
			}
		}
		if add {
			if err := systemguard.EnsureGrantedAccountFieldsTx(ctx, tx, tenantId, fields, changed); err != nil {
				return err
			}
		}
		if err := admins.EnsureRemainTx(ctx, tx); err != nil {
			return err
		}
		return systemguard.EnsureFieldLoosenWithinActorTx(ctx, tx, tenantId, fields)
	})
	if err != nil {
		return err
	}
	for _, userId := range changed {
		systemsession.CleanupAdminSessionCache(ctx, tenantId, userId)
	}
	return nil
}

type roleMemberChange struct {
	tenantId    string
	actor       int64
	superRoleId int64
	roleId      int64
	add         bool
}

// applyTx 返回该用户的角色是否发生变化。
func (c roleMemberChange) applyTx(ctx context.Context, tx gdb.TX, userId int64) (bool, error) {
	if err := systemaccess.CheckUserDataScopeAccess(ctx, userId); err != nil {
		return false, err
	}
	state, err := systemguard.LoadUserProtectionState(ctx, c.tenantId, userId, true)
	if err != nil {
		return false, err
	}
	current, err := systemguard.LoadUserRoleIds(ctx, c.tenantId, userId)
	if err != nil {
		return false, err
	}
	if batchids.Contains(current, c.roleId) == c.add {
		if c.add {
			return false, nil
		}
		return false, ensureRoleNoLongerEffectiveTx(ctx, tx, c.tenantId, userId, c.roleId)
	}
	// 与编辑账号一致：账号现有的权限不能超出操作人，否则先移出它的高权限角色再重置密码就能接管这个账号。
	if err := systemguard.EnsureAccountWithinActorScopeTx(ctx, tx, c.tenantId, userId); err != nil {
		return false, err
	}
	next := slices.DeleteFunc(slices.Clone(current), func(id int64) bool { return id == c.roleId })
	if c.add {
		next = append(next, c.roleId)
		if err := systemguard.EnsureDirectoryRolesTx(ctx, tx, c.tenantId, userId, []int64{c.roleId}); err != nil {
			return false, err
		}
	}
	if err := c.validateSuperAdmin(ctx, userId, state, current, next); err != nil {
		return false, err
	}
	if err := systemguard.EnsureBuiltinAdminRolesManageableTx(ctx, tx, c.tenantId, c.actor, append(slices.Clone(current), c.roleId)); err != nil {
		return false, err
	}
	if err := systemguard.EnsureOwnAdminRoleKeptTx(ctx, tx, c.tenantId, userId, current, next); err != nil {
		return false, err
	}
	if c.add {
		_, err = dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{
			Id: snowflake.GenID(), TenantId: c.tenantId, UserId: userId, RoleId: c.roleId,
		}).Insert()
	} else {
		_, err = dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{TenantId: c.tenantId, UserId: userId, RoleId: c.roleId}).Delete()
		if err == nil {
			err = ensureRoleNoLongerEffectiveTx(ctx, tx, c.tenantId, userId, c.roleId)
		}
	}
	if err != nil {
		return false, err
	}
	return true, systemsession.BumpAdminSessionVersionTx(ctx, tx, c.tenantId, userId)
}

// ensureRoleNoLongerEffectiveTx 去掉手工授予后角色仍然生效，说明它由身份源映射授予，只能在身份源里调整。
func ensureRoleNoLongerEffectiveTx(ctx context.Context, tx gdb.TX, tenantId string, userId, roleId int64) error {
	count, err := tx.Model(consts.EffectiveUserRolesSQL+" ur").Ctx(ctx).Unscoped().
		Where("ur.tenant_id", tenantId).Where("ur.user_id", userId).Where("ur.role_id", roleId).Count()
	if err != nil {
		return err
	}
	if count > 0 {
		return inputerror.Invalid("role.member_from_identity_mapping")
	}
	return nil
}

// validateSuperAdmin 只有平台超级管理员能改动超级管理员的角色，且必须保留一个永久有效的超级管理员。
func (c roleMemberChange) validateSuperAdmin(ctx context.Context, userId int64, state systemguard.UserProtectionState, current, next []int64) error {
	currentHasSuper := batchids.Contains(current, c.superRoleId)
	nextHasSuper := batchids.Contains(next, c.superRoleId)
	if err := systemguard.ValidatePlatformSuperAdminMutationActor(ctx, c.tenantId, c.actor, c.superRoleId, currentHasSuper || nextHasSuper); err != nil {
		return err
	}
	permanent := systemguard.IsPermanentPlatformSuperAdminAccount(state.Status, state.ValidFrom, state.ValidUntil)
	others, err := systemguard.CountPermanentPlatformSuperAdmins(ctx, c.tenantId, c.superRoleId, userId)
	if err != nil {
		return err
	}
	return systemguard.ValidateLastPlatformSuperAdmin(currentHasSuper && permanent, nextHasSuper && permanent, others)
}
