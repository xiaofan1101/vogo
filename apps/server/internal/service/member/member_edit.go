package member

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	membersessions "vogo/internal/service/member/sessioncache"
	systemaccess "vogo/internal/service/system/access"
	systemcredential "vogo/internal/service/system/credential"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
	"vogo/utility/batchids"
	phonevalidation "vogo/utility/phone"
	"vogo/utility/snowflake"
)

// Create 新增租户会员。
func (s *MemberService) Create(ctx context.Context, req *model.MemberCreateInput) error {

	if err := systemuser.ValidateAccountRemark(req.Remark); err != nil {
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
		{field: "phone", changed: strings.TrimSpace(req.Phone) != ""},
		{field: "email", changed: strings.TrimSpace(req.Email) != ""},
		{field: "realName", changed: strings.TrimSpace(req.RealName) != ""},
		{field: "birthday", changed: strings.TrimSpace(req.Birthday) != ""},
		{field: "remark", changed: strings.TrimSpace(req.Remark) != ""},
	} {
		if err := systemaccess.EnsureFieldWritable(fieldPermissions, "member:tenant-member", check.field, check.changed); err != nil {
			return err
		}
	}

	if !isValidMemberIdentity(req.Username) {
		return inputerror.New(consts.CodeParamInvalid, "member.username_required")
	}
	if err := validateMemberStoredValues(req.Gender, req.Status); err != nil {
		return err
	}
	if err := phonevalidation.ValidateOptionalPhone(req.Phone); err != nil {
		return err
	}
	birthday, err := parseMemberBirthday(req.Birthday)
	if err != nil {
		return err
	}

	var (
		tenantId = bizctx.TenantIDOrDefault(ctx)
		userId   = bizctx.UserID(ctx)
		username = normalizeMemberIdentity(req.Username)
		email    = normalizeMemberIdentity(req.Email)
		phone    = strings.TrimSpace(req.Phone)
	)
	if req.Password == "" {
		return inputerror.New(consts.CodeParamMissing, "member.password_required_on_create")
	}
	// 修改已有会员的密码有单独的「重置密码」权限，编辑接口不处理。

	// 新建会员的密码在开事务之前、在本租户的管理名额内哈希（与后台管理员为他人设密码共用按租户计数的池，不占登录的名额）：
	// 名额只包住 bcrypt，各项检查和写入不占名额，也不在事务里做 bcrypt。
	var passwordHash string

	if err := systemcredential.ValidatePassword(ctx, req.Password); err != nil {
		return err
	}
	if passwordHash, err = hashManagedMemberPassword(ctx, tenantId, req.Password); err != nil {
		return err
	}

	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := systemaccess.ValidateFieldServiceInput(ctx, "POST /admin/member/create", req); err != nil {
			return err
		}

		if err := validateMemberAvatarAttachment(ctx, tx, tenantId, req.AvatarAttachmentId, userId, 0); err != nil {
			return err
		}
		if err := validateMemberLevel(ctx, tx, tenantId, req.LevelId, 0); err != nil {
			return err
		}
		if err := validateMemberGroup(ctx, tx, tenantId, req.GroupId); err != nil {
			return err
		}
		memberId := snowflake.GenID()
		_, err = insertMemberWithGeneratedUserID(generateMemberUserID, func(memberUserID string) error {
			return insertMemberInNestedTransaction(ctx, tx, do.TenantMember{
				Id:                 memberId,
				TenantId:           tenantId,
				UserId:             memberUserID,
				Username:           username,
				Phone:              phone,
				Email:              email,
				Password:           passwordHash,
				MustChangePassword: s.configSvc.RuntimeBoolForTenantTx(ctx, tx, tenantId, "security.password.forceChangeOnReset", false),
				Nickname:           req.Nickname,
				RealName:           strings.TrimSpace(req.RealName),
				AvatarAttachmentId: nilMemberAvatarAttachmentId(req.AvatarAttachmentId),
				Gender:             req.Gender,
				Birthday:           birthday,
				LevelId:            nilMemberLevelId(req.LevelId),
				GroupId:            nilMemberGroupId(req.GroupId),
				Status:             req.Status,
				Remark:             req.Remark,
				RegisterAt:         gtime.Now(),
				RegisterIp:         registerClientIpFromContext(ctx),
				CreatedBy:          userId,
			})
		})
		return err
	})
	if err != nil {
		return memberUniqueConflictError(err, true)
	}
	return nil
}

// Update 修改租户会员。
func (s *MemberService) Update(ctx context.Context, req *model.MemberUpdateInput) error {
	if req.Id <= 0 {
		return inputerror.Invalid("member.id_invalid")
	}

	if err := systemuser.ValidateAccountRemark(req.Remark); err != nil {
		return err
	}
	fieldPermissions, err := systemaccess.CurrentFieldPermissions(ctx)
	if err != nil {
		return err
	}

	if !isValidMemberIdentity(req.Username) {
		return inputerror.New(consts.CodeParamInvalid, "member.username_required")
	}
	if err := validateMemberStoredValues(req.Gender, req.Status); err != nil {
		return err
	}
	if err := phonevalidation.ValidateOptionalPhone(req.Phone); err != nil {
		return err
	}
	birthday, err := parseMemberBirthday(req.Birthday)
	if err != nil {
		return err
	}

	var (
		tenantId = bizctx.TenantIDOrDefault(ctx)
		userId   = bizctx.UserID(ctx)
		username = normalizeMemberIdentity(req.Username)
		email    = normalizeMemberIdentity(req.Email)
		phone    = strings.TrimSpace(req.Phone)
	)

	// 修改已有会员的密码有单独的「重置密码」权限，编辑接口不处理。
	if req.Password != "" {
		return inputerror.New(consts.CodeParamInvalid, "member.password_change_use_reset")
	}
	// 新建会员的密码在开事务之前、在本租户的管理名额内哈希（与后台管理员为他人设密码共用按租户计数的池，不占登录的名额）：
	// 名额只包住 bcrypt，各项检查和写入不占名额，也不在事务里做 bcrypt。

	invalidateSessions := false
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := systemaccess.ValidateFieldServiceInput(ctx, "POST /admin/member/update", req); err != nil {
			return err
		}

		if err := checkMemberDataScopeTx(ctx, tx, req.Id); err != nil {
			return err
		}
		var current struct {
			LevelId            int64  `json:"level_id"`
			AvatarAttachmentId int64  `json:"avatar_attachment_id"`
			Status             int    `json:"status"`
			Username           string `json:"username"`
			Phone              string `json:"phone"`
			Email              string `json:"email"`
			RealName           string `json:"real_name"`
			Birthday           string `json:"birthday"`
			Remark             string `json:"remark"`
		}
		if err := dao.TenantMember.Ctx(ctx).TX(tx).
			Fields("COALESCE(level_id, 0) AS level_id, COALESCE(avatar_attachment_id, 0) AS avatar_attachment_id, status, username, phone, email, real_name, COALESCE(TO_CHAR(birthday, 'YYYY-MM-DD'), '') AS birthday, remark").
			Where(do.TenantMember{Id: req.Id, TenantId: tenantId}).
			Scan(&current); err != nil {
			if pgmodel.IsNoRows(err) {
				return inputerror.New(consts.CodeUserNotFound, "member.not_found")
			}
			return err
		}
		if err := validateMemberAvatarAttachment(ctx, tx, tenantId, req.AvatarAttachmentId, userId, current.AvatarAttachmentId); err != nil {
			return err
		}
		for _, check := range []struct {
			field   string
			changed bool
		}{
			{field: "phone", changed: current.Phone != phone},
			{field: "email", changed: current.Email != email},
			{field: "realName", changed: current.RealName != strings.TrimSpace(req.RealName)},
			{field: "birthday", changed: current.Birthday != strings.TrimSpace(req.Birthday)},
			{field: "remark", changed: current.Remark != req.Remark},
		} {
			if err := systemaccess.EnsureFieldWritable(fieldPermissions, "member:tenant-member", check.field, check.changed); err != nil {
				return err
			}
		}
		if err := validateMemberLevel(ctx, tx, tenantId, req.LevelId, current.LevelId); err != nil {
			return err
		}
		if err := validateMemberGroup(ctx, tx, tenantId, req.GroupId); err != nil {
			return err
		}
		// 后台改了邮箱（包括清空），原来的验证不再代表新地址：先清除验证时间再写新邮箱，满足「已验证的邮箱不能为空」约束。
		if current.Email != email {
			if err := clearMemberEmailVerificationTx(ctx, tx, tenantId, req.Id); err != nil {
				return err
			}
		}
		data := do.TenantMember{
			Username:           username,
			Phone:              phone,
			Email:              email,
			Nickname:           req.Nickname,
			RealName:           strings.TrimSpace(req.RealName),
			AvatarAttachmentId: nilMemberAvatarAttachmentId(req.AvatarAttachmentId),
			Gender:             req.Gender,
			LevelId:            nilMemberLevelId(req.LevelId),
			GroupId:            nilMemberGroupId(req.GroupId),
			Status:             req.Status,
			Remark:             req.Remark,
			UpdatedBy:          userId,
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).
			Where(do.TenantMember{Id: req.Id, TenantId: tenantId}).
			Data(data).
			Update(); err != nil {
			return err
		}
		if _, err := dao.TenantMember.Ctx(ctx).TX(tx).
			Where(do.TenantMember{Id: req.Id, TenantId: tenantId}).
			Data(struct {
				Birthday any `orm:"birthday"`
			}{Birthday: birthday}).
			Update(); err != nil {
			return err
		}
		invalidateSessions = req.Status != current.Status || username != current.Username
		if invalidateSessions {
			return systemsession.BumpMemberSessionVersionTx(ctx, tx, tenantId, req.Id)
		}
		return nil
	})
	if err != nil {
		return memberUniqueConflictError(err, true)
	}
	if invalidateSessions {
		membersessions.Cleanup(ctx, tenantId, req.Id)
	}
	return nil
}

func validateMemberLevel(ctx context.Context, tx gdb.TX, tenantId string, levelId, currentLevelId int64) error {
	if levelId <= 0 {
		return nil
	}
	levelModel := dao.TenantMemberLevel.Ctx(ctx).TX(tx).
		Where(do.TenantMemberLevel{Id: levelId, TenantId: tenantId})
	if levelId != currentLevelId {
		levelModel = levelModel.Where(do.TenantMemberLevel{Status: consts.StatusEnabled})
	}
	var level struct {
		Id int64 `json:"id"`
	}
	if err := levelModel.Fields("id").LockUpdate().Scan(&level); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if level.Id == 0 {
		return inputerror.New(consts.CodeParamInvalid, "member.level_unavailable")
	}
	return nil
}

func nilMemberLevelId(levelId int64) interface{} {
	if levelId <= 0 {
		return gdb.Raw("NULL")
	}
	return levelId
}

func validateMemberGroup(ctx context.Context, tx gdb.TX, tenantId string, groupId int64) error {
	if groupId <= 0 {
		return nil
	}
	var group struct {
		Id int64 `json:"id"`
	}
	if err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Fields("id").
		Where(do.TenantMemberGroup{Id: groupId, TenantId: tenantId, Status: consts.StatusEnabled}).
		LockUpdate().Scan(&group); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if group.Id == 0 {
		return inputerror.New(consts.CodeParamInvalid, "member.group_unavailable")
	}
	return nil
}

func nilMemberGroupId(groupId int64) interface{} {
	if groupId <= 0 {
		return gdb.Raw("NULL")
	}
	return groupId
}

func nilMemberAvatarAttachmentId(attachmentId int64) interface{} {
	if attachmentId <= 0 {
		return gdb.Raw("NULL")
	}
	return attachmentId
}

func (s *MemberService) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := memberAuthLockTx(ctx, tx, tenantId); err != nil {
			return err
		}
		for _, id := range ids {
			if err := checkMemberDataScopeTx(ctx, tx, id); err != nil {
				return err
			}
			// 只打删除标记，登录方式不动：在回收站恢复后会员照常使用；本人登录不能撤销管理员的删除。
			if err := softDeleteMemberTx(ctx, tx, tenantId, id, userId); err != nil {
				return err
			}
			if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, tenantId, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		membersessions.Cleanup(ctx, tenantId, id)
	}
	return nil
}

func (s *MemberService) SetStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.New(consts.CodeParamInvalid, "member.status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			if err := checkMemberDataScopeTx(ctx, tx, id); err != nil {
				return err
			}
			result, updateErr := dao.TenantMember.Ctx(ctx).TX(tx).
				Where(do.TenantMember{Id: id, TenantId: tenantId}).
				Data(do.TenantMember{Status: status, UpdatedBy: bizctx.UserID(ctx)}).
				Update()
			if updateErr != nil {
				return updateErr
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return inputerror.New(consts.CodeParamInvalid, "member.not_found")
			}
			if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, tenantId, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		membersessions.Cleanup(ctx, tenantId, id)
	}
	return nil
}

// hashManagedMemberPassword 管理员为会员设置密码时，在本租户的管理名额内做 bcrypt，名额只包住哈希；调用方不能持有事务。
func hashManagedMemberPassword(ctx context.Context, tenantId, password string) (string, error) {
	release, err := systemcredential.AcquireManagedPasswordSlot(ctx, tenantId)
	if err != nil {
		return "", err
	}
	defer release()
	return systemcredential.HashPassword(password)
}

// ResetPassword 管理员重置会员密码：先在短事务里做数据范围和目标检查，通过后才在本租户的管理名额内哈希新密码
// （名额只包住 bcrypt，不在事务里，不占登录的名额）；哈希期间会员可能被移出范围或删除，写入事务里重新检查。
func (s *MemberService) ResetPassword(ctx context.Context, id int64, password string) error {
	if err := systemcredential.ValidatePassword(ctx, password); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	checkTarget := func(ctx context.Context, tx gdb.TX) error {
		if err := checkMemberDataScopeTx(ctx, tx, id); err != nil {
			return err
		}
		target, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: id, TenantId: tenantId, LocalLoginEnabled: true}).Fields("id").LockUpdate().Value()
		if err != nil {
			return err
		}
		if target.Int64() == 0 {
			return inputerror.New(consts.CodeUserNotFound, "member.not_found")
		}
		return nil
	}
	if err := tenancy.Service().WithTenantContext(ctx, tenantId, checkTarget); err != nil {
		return err
	}
	hash, err := hashManagedMemberPassword(ctx, tenantId, password)
	if err != nil {
		return err
	}
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := checkTarget(ctx, tx); err != nil {
			return err
		}
		if err := setMemberPasswordTx(ctx, tx, tenantId, do.TenantMember{Id: id, TenantId: tenantId}, "", hash, false,
			do.TenantMember{MustChangePassword: s.configSvc.RuntimeBoolForTenantTx(ctx, tx, tenantId, "security.password.forceChangeOnReset", false), LoginFailureResetAt: gtime.Now(), UpdatedBy: bizctx.UserID(ctx)}); err != nil {
			return err
		}
		return systemsession.BumpMemberSessionVersionTx(ctx, tx, tenantId, id)
	})
	if err != nil {
		return err
	}
	membersessions.Cleanup(ctx, tenantId, id)
	return nil
}
