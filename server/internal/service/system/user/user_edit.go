package user

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
	systemcredential "vogo/internal/service/system/credential"
	systemguard "vogo/internal/service/system/guard"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/service/system/protection"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/batchids"
	phonevalidation "vogo/utility/phone"
	"vogo/utility/snowflake"
)

// Create 新增用户
func (s *UserService) Create(ctx context.Context, req *model.UserCreateInput) error {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	if err := ValidateAccountRemark(req.Remark); err != nil {
		return err
	}
	fieldPermissions, err := systemaccess.CurrentFieldPermissions(ctx)
	if err != nil {
		return err
	}

	for _, check := range []struct {
		field   string
		changed bool
	}{
		{field: "email", changed: strings.TrimSpace(req.Email) != ""},
		{field: "phone", changed: strings.TrimSpace(req.Phone) != ""},
		{field: "realName", changed: strings.TrimSpace(req.RealName) != ""},
		{field: "validFrom", changed: req.ValidFrom != nil},
		{field: "validUntil", changed: req.ValidUntil != nil},
	} {
		if err := systemaccess.EnsureFieldWritable(fieldPermissions, "system:user", check.field, check.changed); err != nil {
			return err
		}
	}

	if err := phonevalidation.ValidateOptionalPhone(req.Phone); err != nil {
		return err
	}
	if err := systemaccess.ValidateAccountValidityWindow(req.ValidFrom, req.ValidUntil); err != nil {
		return err
	}
	if req.Password == "" {
		return inputerror.New(consts.CodeParamMissing, "user.password_required_on_create")
	}
	// 修改已有账号的密码有单独的「重置密码」权限，编辑接口不处理。

	// 新建账号的密码在开事务之前、在本租户的管理名额内哈希：名额只包住 bcrypt，等待租户授权锁和各项检查时不占名额，
	// 也不在持锁的事务里做 bcrypt。检查不通过时这次哈希作废，代价受本租户名额和接口限流约束。
	var passwordHash string

	if err := systemcredential.ValidatePassword(ctx, req.Password); err != nil {
		return err
	}
	if passwordHash, err = s.hashManagedPassword(ctx, tenantId, req.Password); err != nil {
		return err
	}

	err = protection.GrantChange(ctx, tenantId, false, func(ctx context.Context, tx gdb.TX) error {
		// 编辑已有账号可能移除管理员角色、停用或改有效期，先取租户级授权锁，写入后确认还有管理员。
		// 新建账号带角色时也取同一把锁，与停用、删除其中某个角色互斥，避免各自看不到对方而放宽字段。
		var admins systemguard.TenantAdminGuard
		if len(req.RoleIds) > 0 {
			if err := systemguard.LockTenantGrantTx(ctx, tx, tenantId); err != nil {
				return err
			}
		}
		if err := systemaccess.ValidateFieldServiceInput(ctx, "POST /admin/user/create", req); err != nil {
			return err
		}

		// 新建用户只能放进操作人数据范围内的部门；修改时部门要属于本租户，读出原部门、确认改了部门后再按数据范围检查。

		if err := ensureAccountDeptAssignableTx(ctx, tx, tenantId, req.DeptId); err != nil {
			return err
		}

		for _, postID := range strings.Split(req.PostIds, ",") {
			if strings.TrimSpace(postID) == "" {
				continue
			}
			id, err := strconv.ParseInt(strings.TrimSpace(postID), 10, 64)
			if err != nil || id <= 0 {
				return inputerror.Invalid("user.post_link_invalid")
			}
			post, err := dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{Id: id, TenantId: tenantId}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if post.IsEmpty() {
				return inputerror.Invalid("post.not_found_or_deleted")
			}
		}
		if req.RoleIds != nil {
			if err := systemguard.EnsureTenantRoleIdsAssignable(ctx, tenantId, req.RoleIds); err != nil {
				return err
			}
			if err := systemguard.EnsureUserRoleChangeGrantableTx(ctx, tx, tenantId, int64(0), req.RoleIds); err != nil {
				return err
			}
		}
		if req.DeptScopeIds != nil {
			if err := systemaccess.EnsureTenantDeptIdsAssignable(ctx, tenantId, req.DeptScopeIds); err != nil {
				return err
			}
			if err := systemguard.EnsureUserDeptScopeChangeAssignableTx(ctx, tx, tenantId, int64(0), req.DeptScopeIds); err != nil {
				return err
			}
		}
		superRoleId, err := systemguard.LockPlatformSuperAdminRole(ctx, tenantId)
		if err != nil {
			return err
		}
		// 换角色会改变账号的字段权限：账号原来的字段权限和操作人的字段上限在写入前读取，写入后比较。
		var roleFields *systemguard.MemberFieldSnapshot
		if req.RoleIds != nil {
			existing := []int64{}

			if roleFields, err = systemguard.SnapshotAccountFieldsTx(ctx, tx, tenantId, existing); err != nil {
				return err
			}
		}

		count, err := dao.AdminUser.Ctx(ctx).TX(tx).
			Where(do.AdminUser{Username: req.Username, TenantId: tenantId}).
			Count()
		if err != nil {
			return err
		}
		if count > 0 {
			return inputerror.New(consts.CodeUserExists, "user.username_exists")
		}
		if err = systemguard.ValidatePlatformSuperAdminMutationActor(
			ctx, tenantId, userId, superRoleId, batchids.Contains(req.RoleIds, superRoleId),
		); err != nil {
			return err
		}
		if err := systemguard.EnsureUserQuotaAvailableTx(ctx, tx, tenantId, 1); err != nil {
			return err
		}
		if err := validateUserAvatarAttachmentTx(ctx, tx, tenantId, req.AvatarAttachmentId, userId, 0); err != nil {
			return err
		}

		targetUserId := snowflake.GenID()
		mustChangePassword := s.configSvc.RuntimeBoolForTenantTx(ctx, tx, tenantId, "security.password.forceChangeOnReset", false)
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).Data(do.AdminUser{
			Id:                 targetUserId,
			TenantId:           tenantId,
			Username:           req.Username,
			Password:           passwordHash,
			RealName:           req.RealName,
			AvatarAttachmentId: newUserAvatarAttachmentId(req.AvatarAttachmentId),
			Email:              req.Email,
			Phone:              req.Phone,
			Gender:             req.Gender,
			DeptId:             req.DeptId,
			PostIds:            req.PostIds,
			ValidFrom:          req.ValidFrom,
			ValidUntil:         req.ValidUntil,
			Status:             req.Status,
			Remark:             req.Remark,
			MustChangePassword: mustChangePassword,
			CreatedBy:          userId,
		}).Insert(); err != nil {
			return err
		}
		if err := systemorg.CreateLocalEmployeeTx(ctx, tx, tenantId, targetUserId); err != nil {
			return err
		}

		if req.RoleIds != nil {
			for _, roleId := range req.RoleIds {
				if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{
					Id:       snowflake.GenID(),
					TenantId: tenantId,
					UserId:   targetUserId,
					RoleId:   roleId,
				}).Insert(); err != nil {
					return err
				}
			}
			// 新账号带角色时，合并后的字段权限不能宽于操作人。已有账号写入前已确认不超出操作人，
			// 增减角色后放宽的字段同样不能宽于操作人。
			if len(req.RoleIds) > 0 {
				if err := systemguard.EnsureGrantedAccountFieldsTx(ctx, tx, tenantId, roleFields, []int64{targetUserId}); err != nil {
					return err
				}
			}
			if err := systemguard.EnsureFieldLoosenWithinActorTx(ctx, tx, tenantId, roleFields); err != nil {
				return err
			}
		}
		if req.DeptScopeIds != nil {
			if err := ReplaceUserDeptScopeIdsTx(ctx, tx, tenantId, targetUserId, req.DeptScopeIds, userId); err != nil {
				return err
			}
		}
		if err := admins.EnsureRemainTx(ctx, tx); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}

	if err := s.tenantRuntimeSvc.NotifyQuotaThreshold(ctx, tenantId, "max_users"); err != nil {
		g.Log().Warningf(ctx, "生成用户数配额通知失败 error=%s", safelog.DiagnosticError(err))
	}

	return nil
}

// Update 修改用户
func (s *UserService) Update(ctx context.Context, req *model.UserUpdateInput) error {
	if req.Id <= 0 {
		return inputerror.Invalid("user.id_invalid")
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	if err := ValidateAccountRemark(req.Remark); err != nil {
		return err
	}
	fieldPermissions, err := systemaccess.CurrentFieldPermissions(ctx)
	if err != nil {
		return err
	}

	if err := phonevalidation.ValidateOptionalPhone(req.Phone); err != nil {
		return err
	}
	if err := systemaccess.ValidateAccountValidityWindow(req.ValidFrom, req.ValidUntil); err != nil {
		return err
	}

	// 修改已有账号的密码有单独的「重置密码」权限，编辑接口不处理。
	if req.Password != "" {
		return inputerror.Invalid("user.password_use_reset")
	}

	var (
		targetUserId         int64
		accountAccessChanged bool
		invalidateSessions   bool
	)
	err = protection.GrantChange(ctx, tenantId, true, func(ctx context.Context, tx gdb.TX) error {
		// 编辑已有账号可能移除管理员角色、停用或改有效期，先取租户级授权锁，写入后确认还有管理员。
		// 新建账号带角色时也取同一把锁，与停用、删除其中某个角色互斥，避免各自看不到对方而放宽字段。
		var admins systemguard.TenantAdminGuard

		var guardErr error
		if admins, guardErr = systemguard.GuardTenantAdminsTx(ctx, tx, tenantId); guardErr != nil {
			return guardErr
		}

		if err := systemaccess.ValidateFieldServiceInput(ctx, "POST /admin/user/update", req); err != nil {
			return err
		}

		// 新建用户只能放进操作人数据范围内的部门；修改时部门要属于本租户，读出原部门、确认改了部门后再按数据范围检查。
		if req.DeptId > 0 {
			if err := systemaccess.EnsureTenantDeptIdsAssignableTx(ctx, tx, tenantId, []int64{req.DeptId}); err != nil {
				return err
			}
		}
		for _, postID := range strings.Split(req.PostIds, ",") {
			if strings.TrimSpace(postID) == "" {
				continue
			}
			id, err := strconv.ParseInt(strings.TrimSpace(postID), 10, 64)
			if err != nil || id <= 0 {
				return inputerror.Invalid("user.post_link_invalid")
			}
			post, err := dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{Id: id, TenantId: tenantId}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if post.IsEmpty() {
				return inputerror.Invalid("post.not_found_or_deleted")
			}
		}
		if req.RoleIds != nil {
			if err := systemguard.EnsureTenantRoleIdsAssignable(ctx, tenantId, req.RoleIds); err != nil {
				return err
			}
			if err := systemguard.EnsureUserRoleChangeGrantableTx(ctx, tx, tenantId, req.Id, req.RoleIds); err != nil {
				return err
			}
		}
		if req.DeptScopeIds != nil {
			if err := systemaccess.EnsureTenantDeptIdsAssignable(ctx, tenantId, req.DeptScopeIds); err != nil {
				return err
			}
			if err := systemguard.EnsureUserDeptScopeChangeAssignableTx(ctx, tx, tenantId, req.Id, req.DeptScopeIds); err != nil {
				return err
			}
		}
		superRoleId, err := systemguard.LockPlatformSuperAdminRole(ctx, tenantId)
		if err != nil {
			return err
		}
		// 换角色会改变账号的字段权限：账号原来的字段权限和操作人的字段上限在写入前读取，写入后比较。
		var roleFields *systemguard.MemberFieldSnapshot
		if req.RoleIds != nil {
			existing := []int64{req.Id}

			if roleFields, err = systemguard.SnapshotAccountFieldsTx(ctx, tx, tenantId, existing); err != nil {
				return err
			}
		}

		// 有效期没到或已过也会让账号失效，与停用同样处理。
		if req.Id == userId && !systemaccess.ActiveAt(time.Now(), req.Status, req.ValidFrom, req.ValidUntil) {
			return inputerror.Invalid("user.disable_self")
		}
		if err := systemaccess.CheckUserDataScopeAccess(ctx, req.Id); err != nil {
			return err
		}
		if err := systemguard.EnsureAccountWithinActorScopeTx(ctx, tx, tenantId, req.Id); err != nil {
			return err
		}
		if err := systemguard.EnsureDirectoryProfileTx(ctx, tx, tenantId, req.Id, req.RealName, req.Email, req.Phone, nil); err != nil {
			return err
		}
		if err := systemguard.EnsureDirectoryRolesTx(ctx, tx, tenantId, req.Id, req.RoleIds); err != nil {
			return err
		}
		var currentAccess struct {
			DeptId             int64       `json:"dept_id"`
			Id                 int64       `json:"id"`
			AvatarAttachmentId int64       `json:"avatar_attachment_id"`
			Username           string      `json:"username"`
			RealName           string      `json:"real_name"`
			Email              string      `json:"email"`
			Phone              string      `json:"phone"`
			Status             int         `json:"status"`
			ValidFrom          *gtime.Time `json:"valid_from"`
			ValidUntil         *gtime.Time `json:"valid_until"`
		}
		if err := dao.AdminUser.Ctx(ctx).TX(tx).
			Fields("id, dept_id, COALESCE(avatar_attachment_id, 0) AS avatar_attachment_id, username, real_name, email, phone, status, valid_from, valid_until").
			Where(do.AdminUser{Id: req.Id, TenantId: tenantId}).
			Scan(&currentAccess); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if currentAccess.Id == 0 {
			return inputerror.New(consts.CodeUserNotFound, "user.not_found")
		}
		if err := validateUserAvatarAttachmentTx(ctx, tx, tenantId, req.AvatarAttachmentId, userId, currentAccess.AvatarAttachmentId); err != nil {
			return err
		}
		// 缩短有效期会把自己锁在外面，延长等于给自己续期，自己的有效期只能由别人修改。
		if req.Id == userId && (!sameOptionalGTime(currentAccess.ValidFrom, req.ValidFrom) || !sameOptionalGTime(currentAccess.ValidUntil, req.ValidUntil)) {
			return inputerror.Invalid("user.validity_self")
		}
		for _, check := range []struct {
			field   string
			changed bool
		}{
			{field: "deptId", changed: currentAccess.DeptId != req.DeptId},
			{field: "email", changed: currentAccess.Email != req.Email},
			{field: "phone", changed: currentAccess.Phone != req.Phone},
			{field: "realName", changed: currentAccess.RealName != req.RealName},
			{field: "validFrom", changed: !sameOptionalGTime(currentAccess.ValidFrom, req.ValidFrom)},
			{field: "validUntil", changed: !sameOptionalGTime(currentAccess.ValidUntil, req.ValidUntil)},
		} {
			if err := systemaccess.EnsureFieldWritable(fieldPermissions, "system:user", check.field, check.changed); err != nil {
				return err
			}
		}
		if currentAccess.DeptId != req.DeptId {
			if err := systemguard.EnsureOwnDeptChangeAllowedTx(ctx, tx, req.Id); err != nil {
				return err
			}
			if err := ensureAccountDeptAssignableTx(ctx, tx, tenantId, req.DeptId); err != nil {
				return err
			}
			if err := systemorg.SyncLocalEmployeeDeptTx(ctx, tx, tenantId, req.Id, req.DeptId); err != nil {
				return err
			}
		}
		currentRoleIds, err := systemguard.LoadUserRoleIds(ctx, tenantId, req.Id)
		if err != nil {
			return err
		}
		nextRoleIds := currentRoleIds
		if req.RoleIds != nil {
			nextRoleIds = req.RoleIds
			accountAccessChanged = !batchids.SameSet(currentRoleIds, nextRoleIds)
		}
		currentHasSuperRole := batchids.Contains(currentRoleIds, superRoleId)
		nextHasSuperRole := batchids.Contains(nextRoleIds, superRoleId)
		if err = systemguard.ValidatePlatformSuperAdminMutationActor(
			ctx, tenantId, userId, superRoleId, currentHasSuperRole || nextHasSuperRole,
		); err != nil {
			return err
		}
		if err = systemguard.EnsureBuiltinAdminRolesManageableTx(ctx, tx, tenantId, userId, append(slices.Clone(currentRoleIds), nextRoleIds...)); err != nil {
			return err
		}
		if err = systemguard.EnsureOwnAdminRoleKeptTx(ctx, tx, tenantId, req.Id, currentRoleIds, nextRoleIds); err != nil {
			return err
		}
		currentPermanentSuper := currentHasSuperRole &&
			systemguard.IsPermanentPlatformSuperAdminAccount(currentAccess.Status, currentAccess.ValidFrom, currentAccess.ValidUntil)
		nextPermanentSuper := nextHasSuperRole &&
			systemguard.IsPermanentPlatformSuperAdminAccount(req.Status, req.ValidFrom, req.ValidUntil)
		otherPermanentSuperCount, err := systemguard.CountPermanentPlatformSuperAdmins(ctx, tenantId, superRoleId, req.Id)
		if err != nil {
			return err
		}
		if err = systemguard.ValidateLastPlatformSuperAdmin(currentPermanentSuper, nextPermanentSuper, otherPermanentSuperCount); err != nil {
			return err
		}
		if currentAccess.Username != req.Username {
			duplicate, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Username: req.Username, TenantId: tenantId}).WhereNot("id", req.Id).Count()
			if err != nil {
				return err
			}
			if duplicate > 0 {
				return inputerror.New(consts.CodeUserExists, "user.username_exists")
			}
		}
		accountAccessChanged = currentAccess.DeptId != req.DeptId || currentAccess.Username != req.Username ||
			currentAccess.Status != req.Status ||
			!sameOptionalGTime(currentAccess.ValidFrom, req.ValidFrom) ||
			!sameOptionalGTime(currentAccess.ValidUntil, req.ValidUntil) ||
			accountAccessChanged
		targetUserId = req.Id
		if err = invalidateContactsTx(ctx, tx, tenantId, req.Id, req.Email, req.Phone); err != nil {
			return err
		}
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).
			Where(do.AdminUser{Id: req.Id, TenantId: tenantId}).
			Data(do.AdminUser{
				Username:           req.Username,
				RealName:           req.RealName,
				AvatarAttachmentId: userAvatarAttachmentValue(req.AvatarAttachmentId),
				Email:              req.Email,
				Phone:              req.Phone,
				Gender:             req.Gender,
				DeptId:             req.DeptId,
				PostIds:            req.PostIds,
				Status:             req.Status,
				Remark:             req.Remark,
				UpdatedBy:          userId,
			}).
			Update(); err != nil {
			return err
		}
		if _, err = dao.AdminUser.Ctx(ctx).TX(tx).
			Where(do.AdminUser{Id: req.Id, TenantId: tenantId}).
			Data(struct {
				ValidFrom  any `orm:"valid_from"`
				ValidUntil any `orm:"valid_until"`
			}{ValidFrom: req.ValidFrom, ValidUntil: req.ValidUntil}).
			Update(); err != nil {
			return err
		}
		// 管理员给账号起了新的账号名，恢复备份时的自动改名就处理过了（见 restore_rename.go）。
		if currentAccess.Username != req.Username {
			if err = clearRestoreRenameTx(ctx, tx, tenantId, req.Id); err != nil {
				return err
			}
		}

		if req.RoleIds != nil {
			if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Where(do.AdminUserRole{UserId: targetUserId, TenantId: tenantId}).Delete(); err != nil {
				return err
			}
			for _, roleId := range req.RoleIds {
				if _, err := dao.AdminUserRole.Ctx(ctx).TX(tx).Data(do.AdminUserRole{
					Id:       snowflake.GenID(),
					TenantId: tenantId,
					UserId:   targetUserId,
					RoleId:   roleId,
				}).Insert(); err != nil {
					return err
				}
			}
			if err := systemguard.EnsureFieldLoosenWithinActorTx(ctx, tx, tenantId, roleFields); err != nil {
				return err
			}
		}
		if req.DeptScopeIds != nil {
			if err := ReplaceUserDeptScopeIdsTx(ctx, tx, tenantId, targetUserId, req.DeptScopeIds, userId); err != nil {
				return err
			}
		}
		if err := admins.EnsureRemainTx(ctx, tx); err != nil {
			return err
		}
		invalidateSessions = invalidateSessions || accountAccessChanged
		if invalidateSessions {
			return systemsession.BumpAdminSessionVersionTx(ctx, tx, tenantId, targetUserId)
		}
		return nil
	})
	if err != nil {
		return err
	}

	if invalidateSessions {
		systemsession.CleanupAdminSessionCache(ctx, tenantId, targetUserId)
	}

	return nil
}

func ReplaceUserDeptScopeIdsTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64, deptIds []int64, createdBy int64) error {
	if _, err := dao.AdminUserDataScope.Ctx(ctx).TX(tx).
		Where(do.AdminUserDataScope{UserId: userId, TenantId: tenantId}).
		Delete(); err != nil {
		return err
	}
	for _, deptId := range batchids.UniqueInt64s(deptIds) {
		if deptId <= 0 {
			continue
		}
		if _, err := dao.AdminUserDataScope.Ctx(ctx).TX(tx).Data(do.AdminUserDataScope{
			Id:        snowflake.GenID(),
			TenantId:  tenantId,
			UserId:    userId,
			DeptId:    deptId,
			CreatedBy: createdBy,
		}).Insert(); err != nil {
			return err
		}
	}
	return nil
}

func sameOptionalGTime(left, right *gtime.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.Time.Equal(right.Time)
}
