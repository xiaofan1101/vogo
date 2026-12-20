package user

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	systemguard "vogo/internal/service/system/guard"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/service/system/protection"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

// Delete 删除用户
func (s *sUser) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		admins, err := systemguard.GuardTenantAdminsTx(ctx, tx, tenantId)
		if err != nil {
			return err
		}
		superRoleId, err := systemguard.LockPlatformSuperAdminRole(ctx, tenantId)
		if err != nil {
			return err
		}

		for _, id := range ids {
			if id == userId {
				return inputerror.Invalid("user.delete_self")
			}
			if err := systemaccess.CheckUserDataScopeAccess(ctx, id); err != nil {
				return err
			}
			// 先锁用户行再检查是否担任负责人，与同时设置负责人的事务互斥。
			state, err := systemguard.LoadUserProtectionState(ctx, tenantId, id, true)
			if err != nil {
				return err
			}
			if err := systemorg.EnsureNotDeptLeaderTx(ctx, tx, tenantId, id); err != nil {
				return err
			}
			// 还有未删除的数据以强关系引用这个用户时不删（部门负责人上面已单独提示）。登录日志、公告收件记录、员工档案、外部身份
			// 和目录派生授权是历史引用，不拦：外部身份由下面的 RevokeUserIdentitiesTx 改为已撤销并保留追溯。
			if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "admin_user", id); err != nil {
				return err
			}
			hasSuperRole, err := systemguard.EnsureAccountManageableTx(ctx, tx, tenantId, userId, superRoleId, id)
			if err != nil {
				return err
			}
			currentPermanentSuper := hasSuperRole &&
				systemguard.IsPermanentPlatformSuperAdminAccount(state.Status, state.ValidFrom, state.ValidUntil)
			otherPermanentSuperCount, err := systemguard.CountPermanentPlatformSuperAdmins(ctx, tenantId, superRoleId, id)
			if err != nil {
				return err
			}
			if err = systemguard.ValidateLastPlatformSuperAdmin(currentPermanentSuper, false, otherPermanentSuperCount); err != nil {
				return err
			}
			if err = systemsession.BumpAdminSessionVersionTx(ctx, tx, tenantId, id); err != nil {
				return err
			}
			batchID := snowflake.GenID()
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).
				Where(do.AdminUser{Id: id, TenantId: tenantId}).
				Data(do.AdminUser{DeletedBy: userId, DeleteBatchId: batchID}).
				Update(); err != nil {
				return err
			}
			if _, err := dao.AdminUser.Ctx(ctx).TX(tx).
				Where(do.AdminUser{Id: id, TenantId: tenantId}).
				Delete(); err != nil {
				return err
			}
			if err := systemguard.RevokeUserIdentitiesTx(ctx, tx, tenantId, id, false); err != nil {
				return err
			}
			if err := relations.SoftDeletePermissionRelationsTx(ctx, tx, tenantId, "admin_user", id, userId, batchID); err != nil {
				return err
			}
		}
		return admins.EnsureRemainTx(ctx, tx)
	})
	if err != nil {
		return err
	}

	for _, id := range ids {
		systemsession.CleanupAdminSessionCache(ctx, tenantId, id)
	}
	return nil
}

// SetStatus 修改用户状态
func (s *sUser) SetStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.New(consts.CodeParamInvalid, "user.status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		// 启用不会减少管理员，只有停用需要租户级授权锁。
		var admins systemguard.TenantAdminGuard
		if status != consts.StatusEnabled {
			var guardErr error
			if admins, guardErr = systemguard.GuardTenantAdminsTx(ctx, tx, tenantId); guardErr != nil {
				return guardErr
			}
		}
		superRoleId, err := systemguard.LockPlatformSuperAdminRole(ctx, tenantId)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if id == userId && status != consts.StatusEnabled {
				return inputerror.Invalid("user.disable_self")
			}
			if err = systemaccess.CheckUserDataScopeAccess(ctx, id); err != nil {
				return err
			}
			state, loadErr := systemguard.LoadUserProtectionState(ctx, tenantId, id, true)
			if loadErr != nil {
				return loadErr
			}
			hasSuperRole, roleErr := systemguard.EnsureAccountManageableTx(ctx, tx, tenantId, userId, superRoleId, id)
			if roleErr != nil {
				return roleErr
			}
			currentPermanentSuper := hasSuperRole &&
				systemguard.IsPermanentPlatformSuperAdminAccount(state.Status, state.ValidFrom, state.ValidUntil)
			nextPermanentSuper := hasSuperRole &&
				systemguard.IsPermanentPlatformSuperAdminAccount(status, state.ValidFrom, state.ValidUntil)
			otherPermanentSuperCount, countErr := systemguard.CountPermanentPlatformSuperAdmins(ctx, tenantId, superRoleId, id)
			if countErr != nil {
				return countErr
			}
			if err = systemguard.ValidateLastPlatformSuperAdmin(currentPermanentSuper, nextPermanentSuper, otherPermanentSuperCount); err != nil {
				return err
			}

			result, updateErr := dao.AdminUser.Ctx(ctx).TX(tx).
				Where(do.AdminUser{Id: id, TenantId: tenantId}).
				Data(do.AdminUser{Status: status, UpdatedBy: userId}).
				Update()
			if updateErr != nil {
				return updateErr
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return inputerror.New(consts.CodeParamInvalid, "user.not_found")
			}
			if status != consts.StatusEnabled {
				if err = systemsession.BumpAdminSessionVersionTx(ctx, tx, tenantId, id); err != nil {
					return err
				}
			}
		}
		return admins.EnsureRemainTx(ctx, tx)
	})
	if err != nil {
		return err
	}
	if status != consts.StatusEnabled {
		for _, id := range ids {
			systemsession.CleanupAdminSessionCache(ctx, tenantId, id)
		}
	}
	return nil
}

// RequirePasswordChange 只改变手动要求。已登录的会话没有新编号，不需要下线或刷新会话版本。
// 先按编号依次锁定和校验全部目标，再一次写入，重复设置不更新已有编号。
func (s *sUser) RequirePasswordChange(ctx context.Context, ids []int64, required bool) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	if err := operlog.Require(ctx); err != nil {
		return err
	}
	action := "password-change-request"
	if !required {
		action = "cancel-password-change-request"
		operlog.ReportAction(ctx, action)
	}
	tenantID, actorID := bizctx.TenantIDOrDefault(ctx), bizctx.UserID(ctx)
	if slices.Contains(ids, actorID) {
		return inputerror.Invalid("user.password_change_self")
	}
	return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		superRoleID, err := systemguard.LockPlatformSuperAdminRole(ctx, tenantID)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := ensurePasswordResettableTx(ctx, tx, tenantID, actorID, superRoleID, id); err != nil {
				return err
			}
		}
		var rows []struct {
			Id                      int64
			PasswordChangeRequestId int64
		}
		if err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("id, password_change_request_id").Where(do.AdminUser{TenantId: tenantID}).WhereIn("id", ids).Scan(&rows); err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return inputerror.Invalid("user.not_found")
		}
		targets := make([]int64, 0, len(rows))
		for _, row := range rows {
			if (row.PasswordChangeRequestId != 0) != required {
				targets = append(targets, row.Id)
			}
		}
		if len(targets) == 0 {
			return nil
		}
		var requestID int64
		if required {
			requestID = snowflake.GenID()
		}
		result, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: tenantID}).WhereIn("id", targets).
			Data(do.AdminUser{PasswordChangeRequestId: requestID, UpdatedBy: actorID}).Update()
		if err := pgmodel.RequireAffected(result, err, len(targets), "user.not_found"); err != nil {
			return err
		}
		for _, id := range targets {
			operlog.Record(ctx, "admin_user", action, strconv.FormatInt(id, 10), nil, nil)
		}
		return nil
	})
}

// resetPasswordMaxTargets 一次重置密码最多选中的账号数。每个账号在哈希前后各检查一次（数据范围、本地密码、
// 权限不超出操作人），批量上限 100 会让一个请求持锁做几百次检查；后台页面和接口都限制为 20 个。
const resetPasswordMaxTargets = 20

// ResetPassword 为选中的账号设置同一个新密码；每个账号都按单个重置的规则校验，全部成功才生效。
// 不能重置自己的密码：自己的密码要核对原密码，走修改密码。先在短事务里检查全部目标，通过后才在本租户的管理名额内
// 做 bcrypt（名额只包住哈希，不在事务里）；哈希期间目标可能被修改，写入事务里重新检查后再写。
func (s *sUser) ResetPassword(ctx context.Context, ids []int64, password, operatorCode string) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	if len(ids) > resetPasswordMaxTargets {
		return inputerror.Invalid("user.reset_password_too_many")
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	if slices.Contains(ids, userId) {
		return inputerror.Invalid("user.reset_password_self")
	}
	if err := systemcredential.ValidatePassword(ctx, password); err != nil {
		return err
	}
	var protected []int64
	checkTargets := func(ctx context.Context, tx gdb.TX) error {
		protected = protected[:0]
		if err := systemguard.LockTenantGrantTx(ctx, tx, tenantId); err != nil {
			return err
		}
		superRoleId, err := systemguard.LockPlatformSuperAdminRole(ctx, tenantId)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := ensurePasswordResettableTx(ctx, tx, tenantId, userId, superRoleId, id); err != nil {
				return err
			}
			privileged, err := systemguard.IsPrivilegedAccountTx(ctx, tx, tenantId, id)
			if err != nil {
				return err
			}
			if privileged {
				protected = append(protected, id)
			}
		}
		return nil
	}
	if err := tenancy.Service().WithTenantContext(ctx, tenantId, checkTargets); err != nil {
		return err
	}
	ctx, err = protection.Confirm(ctx, operatorCode)
	if err != nil {
		return err
	}
	if len(protected) > 0 {
		if err = protection.Require(ctx); err != nil {
			return err
		}
	}
	hash, err := s.hashManagedPassword(ctx, tenantId, password)
	if err != nil {
		return err
	}

	err = protection.Write(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := checkTargets(ctx, tx); err != nil {
			return err
		}
		// 密码哈希计算期间授权可能变化。以写事务内的最新集合为准。
		if len(protected) > 0 {
			if err := protection.Require(ctx); err != nil {
				return err
			}
		}
		mustChange := systemconfig.Config().RuntimeBoolForTenantTx(ctx, tx, tenantId, "security.password.forceChangeOnReset", false)
		for _, id := range ids {
			if err := resetUserPasswordTx(ctx, tx, tenantId, userId, id, hash, mustChange); err != nil {
				return err
			}
			if err := systemsession.BumpAdminSessionVersionTx(ctx, tx, tenantId, id); err != nil {
				return err
			}
		}
		return protection.NotifyResetTx(ctx, tx, tenantId, protected)
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		systemsession.CleanupAdminSessionCache(ctx, tenantId, id)
	}
	return nil
}

// ensurePasswordResettableTx 重置密码的目标检查：账号有本地密码、在操作人数据范围内、权限不超出操作人。
func ensurePasswordResettableTx(ctx context.Context, tx gdb.TX, tenantId string, actorId, superRoleId, id int64) error {
	if err := systemguard.EnsureLocalCredentialTx(ctx, tx, tenantId, id); err != nil {
		return err
	}
	if err := systemaccess.CheckUserDataScopeAccessTx(ctx, tx, id); err != nil {
		return err
	}
	_, err := systemguard.EnsureAccountManageableTx(ctx, tx, tenantId, actorId, superRoleId, id)
	return err
}

func resetUserPasswordTx(ctx context.Context, tx gdb.TX, tenantId string, actorId, id int64, hash string, mustChange bool) error {
	return systemcredential.SetAdminPasswordTx(ctx, tx, tenantId, id, "", hash, false, do.AdminUser{MustChangePassword: mustChange, UpdatedBy: actorId})
}

// unassignedDeptId 账号的所属部门为 0 表示未分配部门。
const unassignedDeptId int64 = 0

// ensureAccountDeptAssignableTx 账号要放进的所属部门必须属于本租户、在操作人数据范围内。未分配部门不在任何部门范围里，
// 只有全部数据范围的操作人能设置：否则账号会脱离操作人和上级的部门管辖，只剩全部数据范围的人看得到。负数不是有效部门。
func ensureAccountDeptAssignableTx(ctx context.Context, tx gdb.TX, tenantId string, deptId int64) error {
	if deptId < unassignedDeptId {
		return inputerror.Invalid("user.account_dept_invalid")
	}
	if deptId == unassignedDeptId {
		scope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil || scope.Scope == systemaccess.DataScopeAll {
			return err
		}
		return inputerror.New(consts.CodeNoPermission, "user.dept_outside_scope")
	}
	if err := systemaccess.EnsureTenantDeptIdsAssignableTx(ctx, tx, tenantId, []int64{deptId}); err != nil {
		return err
	}
	return systemaccess.EnsureDeptScopeGrantAssignable(ctx, []int64{deptId})
}

// SetDept 批量调整账号部门，校验与逐个编辑部门一致，并同步本地人员的主部门。
func (s *sUser) SetDept(ctx context.Context, ids []int64, deptId int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantID(ctx)
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		// 与删除、停用、重置密码相同，先锁平台超级管理员角色再改账号，保持锁顺序一致。
		if _, err := systemguard.LockPlatformSuperAdminRole(ctx, tenantId); err != nil {
			return err
		}
		if err := ensureAccountDeptAssignableTx(ctx, tx, tenantId, deptId); err != nil {
			return err
		}
		for _, id := range ids {
			if err := setUserDeptTx(ctx, tx, tenantId, id, deptId); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		systemsession.CleanupAdminSessionCache(ctx, tenantId, id)
	}
	return nil
}

func setUserDeptTx(ctx context.Context, tx gdb.TX, tenantId string, id, deptId int64) error {
	if err := systemaccess.CheckUserDataScopeAccess(ctx, id); err != nil {
		return err
	}
	current, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: id, TenantId: tenantId}).Fields("dept_id").LockUpdate().One()
	if err != nil {
		return err
	}
	if current.IsEmpty() {
		return inputerror.New(consts.CodeUserNotFound, "user.not_found")
	}
	if current["dept_id"].Int64() == deptId {
		return nil
	}
	if err := systemguard.EnsureOwnDeptChangeAllowedTx(ctx, tx, id); err != nil {
		return err
	}
	if err := systemorg.EnsureAccountDeptChangeAllowedTx(ctx, tx, tenantId, id); err != nil {
		return err
	}
	if err := systemorg.SyncLocalEmployeeDeptTx(ctx, tx, tenantId, id, deptId); err != nil {
		return err
	}
	if _, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: id, TenantId: tenantId}).
		Data(do.AdminUser{DeptId: deptId, UpdatedBy: bizctx.UserID(ctx)}).Update(); err != nil {
		return err
	}
	return systemsession.BumpAdminSessionVersionTx(ctx, tx, tenantId, id)
}

func ValidateManualUserLock(now time.Time, actorUserId, targetUserId int64, lockedUntil *gtime.Time) error {
	if actorUserId == targetUserId {
		return inputerror.New(consts.CodeNoPermission, "user.lock_self")
	}
	if lockedUntil == nil || !lockedUntil.Time.After(now) {
		return inputerror.New(consts.CodeParamInvalid, "user.locked_until_past")
	}
	return nil
}

// ensureLockNotShortenedTx 锁定只能延长：新截止时间早于仍然有效的锁定，等于提前解锁，要求操作人有解除锁定权限。
func ensureLockNotShortenedTx(ctx context.Context, tx gdb.TX, tenantId string, actorId, id int64, lockedUntil *gtime.Time) error {
	var current struct {
		Id          int64       `json:"id"`
		LockedUntil *gtime.Time `json:"locked_until"`
	}
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("id, locked_until").Where(do.AdminUser{Id: id, TenantId: tenantId}).LockUpdate().Scan(&current); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if current.Id == 0 {
		return inputerror.New(consts.CodeUserNotFound, "user.not_found")
	}
	if !systemauditlog.AdminUserLockedAt(time.Now(), current.LockedUntil) || !lockedUntil.Time.Before(current.LockedUntil.Time) {
		return nil
	}
	allowed, err := systemaccess.HasAnyAccessCode(ctx, actorId, []string{"system:user:unlock"})
	if err != nil {
		return err
	}
	if !allowed {
		return inputerror.New(consts.CodeNoPermission, "user.shorten_lock_needs_unlock")
	}
	return nil
}

// Lock 手动锁定用户，并立即撤销目标用户现有会话。锁定只能延长，缩短需要解除锁定权限；不影响登录失败计数。
func (s *sUser) Lock(ctx context.Context, id int64, lockedUntil *gtime.Time) error {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	if err := ValidateManualUserLock(time.Now(), userId, id, lockedUntil); err != nil {
		return err
	}

	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		// 锁定期间账号不能登录，与停用一样可能让租户没有可用的管理员。
		admins, err := systemguard.GuardTenantAdminsTx(ctx, tx, tenantId)
		if err != nil {
			return err
		}
		if err := systemaccess.CheckUserDataScopeAccessTx(ctx, tx, id); err != nil {
			return err
		}
		superRoleId, err := systemguard.LockPlatformSuperAdminRoleTx(ctx, tx, tenantId)
		if err != nil {
			return err
		}
		if _, err = systemguard.EnsureAccountManageableTx(ctx, tx, tenantId, userId, superRoleId, id); err != nil {
			return err
		}
		if err := ensureLockNotShortenedTx(ctx, tx, tenantId, userId, id, lockedUntil); err != nil {
			return err
		}

		result, err := dao.AdminUser.Ctx(ctx).TX(tx).
			Where(do.AdminUser{Id: id, TenantId: tenantId}).
			Data(do.AdminUser{LockedUntil: lockedUntil, UpdatedBy: userId}).
			Update()
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return inputerror.New(consts.CodeUserNotFound, "user.not_found")
		}
		if err := admins.EnsureRemainTx(ctx, tx); err != nil {
			return err
		}
		return systemsession.BumpAdminSessionVersionTx(ctx, tx, tenantId, id)
	})
	if err != nil {
		return err
	}
	// 在账号安全的批量操作里随外层事务提交后再清缓存，单独调用时立即清理。
	tenancy.AfterCommit(ctx, func(ctx context.Context) { systemsession.CleanupAdminSessionCache(ctx, tenantId, id) })
	return nil
}

// Unlock 解除管理员手动锁定，并写入失败计数重置点：解锁前各 IP 的登录失败不再计入。
// 重置点只由这里和账号安全的「清除失败次数」写入，后者保留手动锁定。
func (s *sUser) Unlock(ctx context.Context, id int64) error {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := systemaccess.CheckUserDataScopeAccessTx(ctx, tx, id); err != nil {
			return err
		}
		superRoleId, err := systemguard.LockPlatformSuperAdminRoleTx(ctx, tx, tenantId)
		if err != nil {
			return err
		}
		if _, err = systemguard.EnsureAccountManageableTx(ctx, tx, tenantId, userId, superRoleId, id); err != nil {
			return err
		}

		now := gtime.Now()
		result, err := dao.AdminUser.Ctx(ctx).TX(tx).
			Where(do.AdminUser{Id: id, TenantId: tenantId}).
			Data(do.AdminUser{LockedUntil: now, LoginFailureResetAt: now, UpdatedBy: userId}).
			Update()
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return inputerror.New(consts.CodeUserNotFound, "user.not_found")
		}
		return nil
	})
}

// ChangePassword 修改当前用户密码。
func (s *sUser) ChangePassword(ctx context.Context, oldPassword, newPassword string) error {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	// 限流在 bcrypt 之前：被拒绝的尝试不再消耗 CPU，也不能用来爆破旧密码。只有旧密码输错才占次数。
	attempt, err := systemcredential.CurrentPasswordRate(ctx, tenantId, userId)
	if err != nil {
		return err
	}
	defer attempt.Settle()
	// 与登录共用密码校验名额：bcrypt 哈希新密码、在持锁事务里核对旧密码，都在领取名额之后进行。
	release, err := systemcredential.LoginPasswordSlots.Acquire(ctx)
	if err != nil {
		return err
	}
	defer release()
	if err := systemcredential.ValidatePassword(ctx, newPassword); err != nil {
		return err
	}
	hash, err := systemcredential.HashPassword(newPassword)
	if err != nil {
		return err
	}
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := systemguard.EnsureLocalCredentialTx(ctx, tx, tenantId, userId); err != nil {
			return err
		}
		var user struct {
			Id       int64  `json:"id"`
			Password string `json:"password"`
		}
		if err := dao.AdminUser.Ctx(ctx).TX(tx).
			Fields("id, password").
			Where(do.AdminUser{Id: userId, TenantId: tenantId}).
			LockUpdate().
			Scan(&user); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if user.Id == 0 {
			return inputerror.New(consts.CodeUserNotFound, "user.not_found")
		}
		if err := systemcredential.VerifyPassword(user.Password, oldPassword); err != nil {
			attempt.Fail()
			return err
		}
		if oldPassword == newPassword {
			return inputerror.Invalid("auth.new_password_same")
		}
		if err := systemcredential.SetAdminPasswordTx(ctx, tx, tenantId, userId, newPassword, hash, true, do.AdminUser{PasswordChangeRequestId: 0, MustChangePassword: false, UpdatedBy: userId}); err != nil {
			return err
		}
		return systemsession.BumpAdminSessionVersionTx(ctx, tx, tenantId, userId)
	})
	if err != nil {
		return err
	}
	systemsession.CleanupAdminSessionCache(ctx, tenantId, userId)
	return nil
}
