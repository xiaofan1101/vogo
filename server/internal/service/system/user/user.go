package user

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/notification/preference"
	systemaccess "vogo/internal/service/system/access"
	attachmentservice "vogo/internal/service/system/attachment"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	systemguard "vogo/internal/service/system/guard"
	"vogo/internal/service/system/protection"
	runtimeservice "vogo/internal/service/tenant/runtime"
	phonevalidation "vogo/utility/phone"
)

type UserService struct {
	attachmentSvc    *attachmentservice.Service
	configSvc        *systemconfig.Service
	tenantRuntimeSvc *runtimeservice.Service

	hashManagedPassword func(context.Context, string, string) (string, error)
}

var userService = &UserService{
	attachmentSvc:       attachmentservice.Default(),
	configSvc:           systemconfig.New(),
	tenantRuntimeSvc:    runtimeservice.New(),
	hashManagedPassword: systemcredential.HashManagedPassword}

func Default() *UserService { return userService }

// 字段守卫比对字段前调用的服务层数据范围检查（见 fieldpolicy.RecordAccess），由拥有资源的包登记。
func init() {
	fieldpolicy.RegisterRecordAccess("system:user", fieldpolicy.Int64RecordAccess(systemaccess.CheckUserDataScopeAccessTx))
}

// GetCurrentProfile 返回个人中心显示的当前账号资料，含所属部门、岗位、角色和登录时间。
func (s *UserService) GetCurrentProfile(ctx context.Context) (*model.CurrentUserProfile, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var row struct {
		model.CurrentUserProfile
		PostIds string `json:"post_ids"`
	}
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.AdminUser.Ctx(ctx).TX(tx).As("u").
			LeftJoin("admin_dept d", "d.id = u.dept_id AND d.tenant_id = u.tenant_id AND d.deleted_at IS NULL").
			Fields("u.id AS user_id, u.username, u.real_name, u.email, u.phone, u.gender, u.identity_source_id, "+
				"u.post_ids, u.last_login_at, u.created_at, COALESCE(d.name, '') AS dept_name").
			Where("u.id", bizctx.UserID(ctx)).Where("u.tenant_id", tenantId).
			Scan(&row); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if row.UserId == 0 {
			return inputerror.New(consts.CodeUserNotFound, "user.not_found")
		}
		// 角色、岗位名称与用户管理列表同一种取法；本人看自己的资料，不受字段权限限制。
		names := []model.UserItem{{Id: row.UserId, PostIds: row.PostIds}}
		if err := fillUserRoleAndPostNamesTx(ctx, tx, tenantId, names, true); err != nil {
			return err
		}
		row.RoleNames, row.PostNames = names[0].RoleNames, names[0].PostNames
		return nil
	})
	if err != nil {
		return nil, err
	}
	profile := row.CurrentUserProfile
	return &profile, nil
}

// 验证状态属于具体地址，修改地址时和个人资料一起提交。
func invalidateContactsTx(ctx context.Context, tx gdb.TX, tenant string, id int64, email, phone string) error {
	where := do.AdminUser{Id: id, TenantId: tenant}
	var current struct{ Email, Phone string }
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Where(where).Fields("email,phone").LockUpdate().Scan(&current); err != nil {
		return err
	}
	update := g.Map{}
	email, phone = strings.TrimSpace(email), strings.TrimSpace(phone)
	current.Email, current.Phone = strings.TrimSpace(current.Email), strings.TrimSpace(current.Phone)
	if current.Email != email {
		update[dao.AdminUser.Columns().EmailVerifiedAt] = nil
	}
	if current.Phone != phone {
		update[dao.AdminUser.Columns().PhoneVerifiedAt] = nil
	}
	if len(update) == 0 {
		return nil
	}
	if err := protection.ProtectContactsTx(ctx, tx, tenant, id, current.Email, current.Phone, email, phone); err != nil {
		return err
	}
	return pgmodel.RequireOne(dao.AdminUser.Ctx(ctx).TX(tx).Where(where).Data(update).Update())
}

func (s *UserService) UpdateCurrentProfile(ctx context.Context, input model.UpdateCurrentUserProfileInput) error {
	if err := phonevalidation.ValidateOptionalPhone(input.Phone); err != nil {
		return err
	}
	return protection.Write(ctx, bizctx.TenantIDOrDefault(ctx), func(ctx context.Context, tx gdb.TX) error {
		if err := systemguard.LockTenantGrantTx(ctx, tx, bizctx.TenantIDOrDefault(ctx)); err != nil {
			return err
		}
		if err := systemguard.EnsureDirectoryProfileTx(ctx, tx, bizctx.TenantIDOrDefault(ctx), bizctx.UserID(ctx), strings.TrimSpace(input.RealName), strings.TrimSpace(input.Email), strings.TrimSpace(input.Phone), nil); err != nil {
			return err
		}
		if err := invalidateContactsTx(ctx, tx, bizctx.TenantIDOrDefault(ctx), bizctx.UserID(ctx), input.Email, input.Phone); err != nil {
			return err
		}
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).
			Where(do.AdminUser{Id: bizctx.UserID(ctx), TenantId: bizctx.TenantIDOrDefault(ctx)}).
			Data(do.AdminUser{
				RealName:  strings.TrimSpace(input.RealName),
				Email:     strings.TrimSpace(input.Email),
				Phone:     strings.TrimSpace(input.Phone),
				Gender:    input.Gender,
				UpdatedBy: bizctx.UserID(ctx),
			}).
			Update()
		return err
	})
}

func (s *UserService) GetNotificationPreferences(ctx context.Context) (model.NotificationPreferences, error) {
	var row struct {
		Preferences *gjson.Json `json:"notification_preferences"`
	}
	if err := dao.AdminUser.Ctx(ctx).
		Fields("notification_preferences").
		Where(do.AdminUser{Id: bizctx.UserID(ctx), TenantId: bizctx.TenantIDOrDefault(ctx)}).
		Scan(&row); err != nil {
		if pgmodel.IsNoRows(err) {
			return model.NotificationPreferences{}, inputerror.New(consts.CodeUserNotFound, "user.not_found")
		}
		return model.NotificationPreferences{}, err
	}
	return preference.Of(row.Preferences), nil
}

func (s *UserService) UpdateNotificationPreferences(ctx context.Context, preferences model.NotificationPreferences) error {
	tenant, id := bizctx.TenantIDOrDefault(ctx), bizctx.UserID(ctx)
	return protection.Write(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if !preferences.AccountSecurity {
			if err := protectAlertsOffTx(ctx, tx, tenant, id); err != nil {
				return err
			}
		}
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{Id: id, TenantId: tenant}).
			Data(do.AdminUser{NotificationPreferences: gjson.New(preferences), UpdatedBy: id}).Update()
		return err
	})
}

// protectAlertsOffTx 只在「账户安全」由开变关时复核。锁住本人这一行再读，避免和同时进来的「重新打开」交错，不经复核又关掉。
func protectAlertsOffTx(ctx context.Context, tx gdb.TX, tenant string, id int64) error {
	if err := systemguard.LockTenantGrantTx(ctx, tx, tenant); err != nil {
		return err
	}
	var row struct {
		Preferences *gjson.Json `json:"notification_preferences"`
	}
	if err := dao.AdminUser.Ctx(ctx).TX(tx).Fields("notification_preferences").
		Where(do.AdminUser{Id: id, TenantId: tenant}).LockUpdate().Scan(&row); err != nil {
		if pgmodel.IsNoRows(err) {
			return inputerror.New(consts.CodeUserNotFound, "user.not_found")
		}
		return err
	}
	if !preference.Of(row.Preferences).AccountSecurity {
		return nil
	}
	return protection.ProtectAlertsOffTx(ctx, tx, tenant, id)
}

// GetUserInfo 获取当前用户信息
func (s *UserService) GetUserInfo(ctx context.Context, userId int64) (res *model.UserInfoOutput, err error) {
	tenantId := bizctx.TenantID(ctx)

	var user struct {
		Id                      int64       `json:"id"`
		Username                string      `json:"username"`
		RealName                string      `json:"real_name"`
		AvatarAttachmentId      int64       `json:"avatar_attachment_id"`
		PasswordChangeRequestID int64       `json:"password_change_request_id"`
		MustChangePassword      bool        `json:"must_change_password"`
		IdentitySourceId        int64       `json:"identity_source_id"`
		LocalLoginEnabled       bool        `json:"local_login_enabled"`
		MfaRequired             bool        `json:"mfa_required"`
		MfaEnabledAt            *gtime.Time `json:"mfa_enabled_at"`
		PasswordChangedAt       *gtime.Time `json:"password_changed_at"`
	}

	err = dao.AdminUser.Ctx(ctx).
		Fields("id, username, real_name, COALESCE(avatar_attachment_id, 0) AS avatar_attachment_id, must_change_password, password_change_request_id, identity_source_id, local_login_enabled, mfa_required, mfa_enabled_at, password_changed_at").
		Where(do.AdminUser{Id: userId, TenantId: tenantId}).
		Scan(&user)
	if err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	if user.Id == 0 {
		return nil, systemaccess.AuthSessionExpiredError()
	}

	roleIds, err := systemaccess.RoleIdsForUser(ctx, tenantId, userId)
	if err != nil {
		return nil, err
	}
	roleCodes := make([]string, 0, len(roleIds))
	if len(roleIds) > 0 {
		roleCodeVals, roleErr := dao.AdminRole.Ctx(ctx).
			Fields("code").
			Where(do.AdminRole{TenantId: tenantId}).
			WhereIn("id", roleIds).
			Array()
		if roleErr != nil {
			return nil, roleErr
		}
		for _, value := range roleCodeVals {
			roleCodes = append(roleCodes, value.String())
		}
	}

	// 后台打开页面时读一次维护状态，在维护中时页面顶部中间显示「维护中」，悬停提示只能查看、不能修改。
	maintenance, err := tenancy.Maintenance(ctx, tenantId)
	if err != nil {
		return nil, err
	}
	if maintenance == nil {
		maintenance = &tenancy.MaintenanceState{}
	}
	avatar, avatarExpiresAt := signUserAvatar(ctx, tenantId, user.AvatarAttachmentId)
	passwordExpired := systemcredential.AdminPasswordExpired(user.PasswordChangedAt, user.LocalLoginEnabled, user.IdentitySourceId,
		s.configSvc.RuntimeIntForTenant(ctx, tenantId, systemconfig.PasswordMaxAgeDaysKey, 0), time.Now())
	requested := bizctx.Current(ctx).RequiresPasswordChange(user.PasswordChangeRequestID)
	return &model.UserInfoOutput{
		UserId:                         user.Id,
		TenantId:                       tenantId,
		Username:                       user.Username,
		RealName:                       user.RealName,
		Avatar:                         avatar,
		AvatarExpiresAt:                avatarExpiresAt,
		Roles:                          roleCodes,
		HomePath:                       s.configSvc.RuntimeString(ctx, "tenant.defaultHomePath", "/analytics"),
		Desc:                           "",
		MustChangePassword:             user.MustChangePassword || requested || passwordExpired,
		SessionPasswordChangeRequested: requested,
		PasswordExpired:                passwordExpired,
		MfaSetupRequired: systemcredential.AccountMfaSetupRequired(user.MfaEnabledAt, func() bool {
			return user.MfaRequired || s.configSvc.RuntimeBoolForTenant(ctx, tenantId, systemconfig.AdminMfaRequiredKey, false)
		}),
		LocalPassword:              systemcredential.HasLocalPassword(user.IdentitySourceId, user.LocalLoginEnabled),
		TenantMaintenance:          maintenanceScope(maintenance),
		TenantMaintenanceStartedAt: maintenance.StartedAt,
	}, nil
}

// maintenanceScope 是页面初始化返回的维护范围：tenant 这个租户单独设的维护，platform 平台整体维护，不在维护中时为空。
func maintenanceScope(state *tenancy.MaintenanceState) string {
	switch {
	case state.StartedAt == nil:
		return ""
	case state.Platform:
		return "platform"
	}
	return "tenant"
}
