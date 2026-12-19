package user

import (
	"context"
	"slices"
	"strconv"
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
	"vogo/internal/library/listfilter"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	systemcsvio "vogo/internal/service/system/csvio"
	systemguard "vogo/internal/service/system/guard"
	systemorg "vogo/internal/service/system/org"
	"vogo/internal/service/system/protection"
	systemsession "vogo/internal/service/system/session"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/utility/batchids"
	phonevalidation "vogo/utility/phone"
	"vogo/utility/snowflake"
)

type sUser struct {
	hashManagedPassword func(context.Context, string, string) (string, error)
}

var userService = &sUser{hashManagedPassword: systemcredential.HashManagedPassword}

func User() *sUser {
	return userService
}

// 字段守卫比对字段前调用的服务层数据范围检查（见 fieldpolicy.RecordAccess），由拥有资源的包登记。
func init() {
	fieldpolicy.RegisterRecordAccess("system:user", fieldpolicy.Int64RecordAccess(systemaccess.CheckUserDataScopeAccessTx))
}

// GetCurrentProfile 返回个人中心显示的当前账号资料，含所属部门、岗位、角色和登录时间。
func (s *sUser) GetCurrentProfile(ctx context.Context) (*model.CurrentUserProfile, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var row struct {
		model.CurrentUserProfile
		PostIds string `json:"post_ids"`
	}
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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

func (s *sUser) UpdateCurrentProfile(ctx context.Context, input model.UpdateCurrentUserProfileInput) error {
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

func (s *sUser) GetNotificationPreferences(ctx context.Context) (model.NotificationPreferences, error) {
	preferences := model.NotificationPreferences{
		AccountSecurity: true,
		SystemMessage:   true,
		TodoTask:        true,
	}
	var row struct {
		Preferences *gjson.Json `json:"notification_preferences"`
	}
	if err := dao.AdminUser.Ctx(ctx).
		Fields("notification_preferences").
		Where(do.AdminUser{Id: bizctx.UserID(ctx), TenantId: bizctx.TenantIDOrDefault(ctx)}).
		Scan(&row); err != nil {
		if pgmodel.IsNoRows(err) {
			return preferences, inputerror.New(consts.CodeUserNotFound, "user.not_found")
		}
		return preferences, err
	}
	if row.Preferences != nil {
		if err := row.Preferences.Scan(&preferences); err != nil {
			return preferences, err
		}
	}
	return preferences, nil
}

func (s *sUser) UpdateNotificationPreferences(ctx context.Context, preferences model.NotificationPreferences) error {
	_, err := dao.AdminUser.Ctx(ctx).
		Where(do.AdminUser{Id: bizctx.UserID(ctx), TenantId: bizctx.TenantIDOrDefault(ctx)}).
		Data(do.AdminUser{
			NotificationPreferences: gjson.New(preferences),
			UpdatedBy:               bizctx.UserID(ctx),
		}).
		Update()
	return err
}

// GetUserInfo 获取当前用户信息
func (s *sUser) GetUserInfo(ctx context.Context, userId int64) (res *model.UserInfoOutput, err error) {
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
		systemconfig.Config().RuntimeIntForTenant(ctx, tenantId, systemconfig.PasswordMaxAgeDaysKey, 0), time.Now())
	requested := bizctx.Current(ctx).RequiresPasswordChange(user.PasswordChangeRequestID)
	return &model.UserInfoOutput{
		UserId:                         user.Id,
		TenantId:                       tenantId,
		Username:                       user.Username,
		RealName:                       user.RealName,
		Avatar:                         avatar,
		AvatarExpiresAt:                avatarExpiresAt,
		Roles:                          roleCodes,
		HomePath:                       systemconfig.Config().RuntimeString(ctx, "tenant.defaultHomePath", "/analytics"),
		Desc:                           "",
		MustChangePassword:             user.MustChangePassword || requested || passwordExpired,
		SessionPasswordChangeRequested: requested,
		PasswordExpired:                passwordExpired,
		MfaSetupRequired: systemcredential.AccountMfaSetupRequired(user.MfaEnabledAt, func() bool {
			return user.MfaRequired || systemconfig.Config().RuntimeBoolForTenant(ctx, tenantId, systemconfig.AdminMfaRequiredKey, false)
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

// List 获取用户分页列表
func (s *sUser) List(ctx context.Context, req *model.UserListInput) (*model.UserListOutput, error) {
	tenantId := bizctx.TenantID(ctx)
	var result *model.UserListOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		result, err = s.listTx(ctx, tx, tenantId, req)
		return err
	})
	return result, err
}

func (s *sUser) listTx(ctx context.Context, tx gdb.TX, tenantId string, req *model.UserListInput) (*model.UserListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	dataScope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}

	ctx, policyErr := systemaccess.PrepareExportReadContext(ctx, "system:user", req)
	if policyErr != nil {
		return nil, policyErr
	}
	fieldPermissions, err := systemaccess.CurrentFieldPermissions(ctx)
	if err != nil {
		return nil, err
	}
	if err := validateUserSearchFields(fieldPermissions, req); err != nil {
		return nil, err
	}
	searchNow := time.Now()
	filters, err := listfilter.Prepare(ctx, tx, tenantId, "user", req.Filters, func(field string) bool { return fieldPermissions.CanView("system:user", field) })
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		// 部门名筛选需要这次关联。显式限定两边的有效行，避免 ORM 再把 d.deleted_at
		// 写进 WHERE，使 PostgreSQL 在未按部门名筛选时能从计数和 ID 分页中消去左连接。
		model := dao.AdminUser.Ctx(ctx).TX(tx).
			As("u").Unscoped().
			LeftJoin("admin_dept d", "d.id = u.dept_id AND d.tenant_id = u.tenant_id AND d.deleted_at IS NULL").
			Where("u.tenant_id", tenantId).WhereNull("u.deleted_at")
		if req.Username != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "u.username ILIKE ?"), pgmodel.LikeContains(req.Username))
		}
		if req.RealName != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "u.real_name ILIKE ?"), pgmodel.LikeContains(req.RealName))
		}
		if req.DeptId > 0 {
			model = model.Where("u.dept_id", req.DeptId)
		}
		if req.Status > 0 {
			model = model.Where("u.status", req.Status)
		}
		model = createdRange.Apply(model, "u.created_at")
		if req.Phone != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "u.phone ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(req.Phone)))
		}
		if req.Email != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "u.email ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(req.Email)))
		}
		if req.RoleId > 0 {
			roles := tx.Model(consts.EffectiveUserRolesSQL+" ur").Ctx(ctx).Unscoped().Fields("ur.user_id").
				InnerJoin("admin_role role_filter", "role_filter.id = ur.role_id AND role_filter.tenant_id = ur.tenant_id AND role_filter.deleted_at IS NULL").
				Where("ur.tenant_id", tenantId).Where("ur.role_id", req.RoleId)
			model = model.WhereIn("u.id", roles)
		}
		if req.LockedState == "locked" {
			model = model.WhereGT("u.locked_until", searchNow)
		}
		if req.LockedState == "unlocked" {
			model = model.Where("(u.locked_until IS NULL OR u.locked_until <= ?)", searchNow)
		}
		return systemaccess.ApplyDataScopeModelCondition(model, systemaccess.DataScopeColumns{
			Alias:        "u",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, dataScope)
	}

	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	order := listfilter.Order(ctx, "user", "u.", "u.id DESC")
	type userRow struct {
		model.AuditInfo
		Id                      int64       `json:"id"`
		Username                string      `json:"username"`
		RealName                string      `json:"real_name"`
		AvatarAttachmentId      int64       `json:"avatar_attachment_id"`
		Email                   string      `json:"email"`
		Phone                   string      `json:"phone"`
		Gender                  int         `json:"gender"`
		IdentitySourceId        int64       `json:"identity_source_id"`
		DeptId                  int64       `json:"dept_id"`
		DeptName                string      `json:"dept_name"`
		PostIds                 string      `json:"post_ids"`
		ValidFrom               *gtime.Time `json:"valid_from"`
		ValidUntil              *gtime.Time `json:"valid_until"`
		LockedUntil             *gtime.Time `json:"locked_until"`
		PasswordChangeRequested bool        `json:"password_change_requested"`
		MfaEnabled              bool        `json:"mfa_enabled"`
		LastLoginAt             *gtime.Time `json:"last_login_at"`
		RestoreRenamedFrom      string      `json:"restore_renamed_from"`
		RestoreRenamedAt        *gtime.Time `json:"restore_renamed_at"`
		Status                  int         `json:"status"`
		Remark                  string      `json:"remark"`
	}
	var items []userRow
	if err := pgmodel.OrderedPage(buildModel(), "u.id", order, req.Page, req.PageSize).
		Fields("u.id, u.username, u.real_name, COALESCE(u.avatar_attachment_id, 0) AS avatar_attachment_id, u.email, u.phone, u.gender, u.identity_source_id, u.dept_id, u.post_ids, u.valid_from, u.valid_until, u.locked_until, u.last_login_at, u.status, u.remark, u.created_by, u.updated_by, u.created_at, u.updated_at, COALESCE(d.name, '') as dept_name, u.mfa_enabled_at IS NOT NULL AS mfa_enabled, u.password_change_request_id <> 0 AS password_change_requested, COALESCE(u.restore_renamed_from, '') AS restore_renamed_from, u.restore_renamed_at").
		Scan(&items); err != nil {
		return nil, err
	}
	superRoleId, err := systemaccess.PlatformSuperAdminRoleId(ctx, tenantId, false)
	if err != nil {
		return nil, err
	}
	permanentSuperCount, err := systemguard.CountPermanentPlatformSuperAdmins(ctx, tenantId, superRoleId, 0)
	if err != nil {
		return nil, err
	}

	result := make([]model.UserItem, 0, len(items))
	now := time.Now()
	for _, item := range items {
		if !fieldPermissions.CanView("system:user", "email") {
			item.Email = ""
		}
		if !fieldPermissions.CanView("system:user", "phone") {
			item.Phone = ""
		}
		if !fieldPermissions.CanView("system:user", "realName") {
			item.RealName = ""
		}
		if !fieldPermissions.CanView("system:user", "validFrom") {
			item.ValidFrom = nil
		}
		if !fieldPermissions.CanView("system:user", "validUntil") {
			item.ValidUntil = nil
		}
		roleIds, err := systemguard.LoadUserRoleIds(ctx, tenantId, item.Id)
		if err != nil {
			return nil, err
		}
		isPlatformSuperAdmin := batchids.Contains(roleIds, superRoleId)
		isPermanentPlatformSuperAdmin := isPlatformSuperAdmin &&
			systemguard.IsPermanentPlatformSuperAdminAccount(item.Status, item.ValidFrom, item.ValidUntil)
		deptScopeIds, err := systemaccess.LoadUserDeptScopeIds(ctx, tenantId, item.Id)
		if err != nil {
			return nil, err
		}

		result = append(result, model.UserItem{
			AuditInfo:                item.AuditInfo,
			Id:                       item.Id,
			IdentitySourceId:         item.IdentitySourceId,
			Username:                 item.Username,
			RealName:                 item.RealName,
			AvatarAttachmentId:       item.AvatarAttachmentId,
			Email:                    item.Email,
			Phone:                    item.Phone,
			Gender:                   item.Gender,
			DeptId:                   item.DeptId,
			DeptName:                 item.DeptName,
			PostIds:                  item.PostIds,
			RoleIds:                  batchids.Strings(roleIds),
			IsPlatformSuperAdmin:     isPlatformSuperAdmin,
			IsLastPlatformSuperAdmin: isPermanentPlatformSuperAdmin && permanentSuperCount == 1,
			DeptScopeIds:             batchids.Strings(deptScopeIds),
			ValidFrom:                item.ValidFrom,
			ValidUntil:               item.ValidUntil,
			LockedUntil:              item.LockedUntil,
			IsLocked:                 systemauditlog.AdminUserLockedAt(now, item.LockedUntil),
			PasswordChangeRequested:  item.PasswordChangeRequested,
			MfaEnabled:               item.MfaEnabled,
			LastLoginAt:              item.LastLoginAt,
			RestoreRenamedFrom:       item.RestoreRenamedFrom,
			RestoreRenamedAt:         item.RestoreRenamedAt,
			Status:                   item.Status,
			Remark:                   item.Remark,
		})
	}
	if err := audituser.FillTx(ctx, tx, tenantId, result, func(item *model.UserItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	if err := fillUserRoleAndPostNamesTx(ctx, tx, tenantId, result, fieldPermissions.CanView("system:user", "postIds")); err != nil {
		return nil, err
	}
	signUserAvatars(ctx, tenantId, result)

	return &model.UserListOutput{SearchableFields: userSearchableFields(fieldPermissions), Items: result, Total: total}, nil
}

// fillUserRoleAndPostNamesTx 为一页用户一次性补全角色、岗位名称。
func fillUserRoleAndPostNamesTx(ctx context.Context, tx gdb.TX, tenantId string, items []model.UserItem, canViewPosts bool) error {
	if len(items) == 0 {
		return nil
	}
	userIds := make([]int64, 0, len(items))
	postIds := make([]int64, 0)
	for _, item := range items {
		userIds = append(userIds, item.Id)
		if canViewPosts {
			postIds = append(postIds, parseInt64CSV(item.PostIds)...)
		}
	}
	var roles []struct {
		UserId int64  `json:"user_id"`
		Name   string `json:"name"`
	}
	if err := tx.Model(consts.EffectiveUserRolesSQL+" ur").Ctx(ctx).Unscoped().
		InnerJoin("admin_role r", "r.id = ur.role_id AND r.tenant_id = ur.tenant_id AND r.deleted_at IS NULL").
		Where("ur.tenant_id", tenantId).WhereIn("ur.user_id", userIds).
		Fields("ur.user_id, r.name").Order("r.sort ASC, r.id ASC").Scan(&roles); err != nil {
		return err
	}
	roleNames := make(map[int64][]string, len(items))
	for _, role := range roles {
		roleNames[role.UserId] = append(roleNames[role.UserId], role.Name)
	}
	postNames := map[int64]string{}
	if len(postIds) > 0 {
		var posts []struct {
			Id   int64  `json:"id"`
			Name string `json:"name"`
		}
		if err := dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{TenantId: tenantId}).WhereIn("id", batchids.UniqueInt64s(postIds)).Fields("id,name").Scan(&posts); err != nil {
			return err
		}
		for _, post := range posts {
			postNames[post.Id] = post.Name
		}
	}
	for index := range items {
		items[index].RoleNames = roleNames[items[index].Id]
		items[index].PostNames = []string{}
		for _, id := range parseInt64CSV(items[index].PostIds) {
			if name, ok := postNames[id]; ok {
				items[index].PostNames = append(items[index].PostNames, name)
			}
		}
		if items[index].RoleNames == nil {
			items[index].RoleNames = []string{}
		}
	}
	return nil
}

// parseInt64CSV 解析以逗号分隔的 ID，忽略空白和无效项。
func parseInt64CSV(value string) []int64 {
	ids := make([]int64, 0)
	for _, part := range strings.Split(value, ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

func formatOptionalGTime(value *gtime.Time) string {
	if value == nil {
		return ""
	}
	return value.Time.Format("2006-01-02 15:04:05")
}

func (s *sUser) ExportCSV(ctx context.Context, input model.UserCSVExportInput) (*systemcsvio.CSVDownload, int64, error) {
	return systemaccess.PrepareFieldCSVDownload(ctx, "system:user", func(writer *systemcsvio.CsvDownloadWriter) error {
		if err := writer.Write(systemaccess.ExportFieldColumns["user"]); err != nil {
			return err
		}
		names, err := loadUserExportNames(ctx, bizctx.TenantIDOrDefault(ctx))
		if err != nil {
			return err
		}
		for page := 1; ; page++ {
			result, err := s.ExportCSVPage(ctx, input, page)
			if err != nil {
				return err
			}
			if input.ExpectedTotal != nil && (result.Total != *input.ExpectedTotal || len(result.Items) != min(100, result.Total-(page-1)*100)) {
				return inputerror.Invalid("export.data_scope_changed")
			}
			for _, item := range result.Items {
				if err := writer.Write([]string{
					item.Username, "", item.RealName, item.Email, item.Phone,
					strconv.Itoa(item.Gender), names.deptPath[item.DeptId], names.codes(names.postCode, parseInt64CSV(item.PostIds)),
					names.codes(names.roleCode, parseInt64CSV(strings.Join(item.RoleIds, ","))), formatOptionalGTime(item.ValidFrom), formatOptionalGTime(item.ValidUntil),
					strconv.Itoa(item.Status),
					item.Remark, formatOptionalGTime(item.CreatedAt),
				}); err != nil {
					return err
				}
			}
			if err := writer.Flush(); err != nil {
				return err
			}
			if page*100 >= result.Total {
				return systemsession.ValidateAdminCSVExportActor(
					ctx,
					bizctx.TenantIDOrDefault(ctx),
					input.ActorUserId,
					input.ActorSessionVersion,
				)
			}
		}
	})
}

func (s *sUser) ExportCSVPage(ctx context.Context, input model.UserCSVExportInput, page int) (*model.UserListOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var result *model.UserListOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantId, input.ActorUserId, input.ActorSessionVersion); err != nil {
			return err
		}
		var err error
		result, err = s.listTx(ctx, tx, tenantId, &model.UserListInput{
			Filters: input.Filters,
			Phone:   input.Phone, Email: input.Email, RoleId: input.RoleId, LockedState: input.LockedState, CreatedFrom: input.CreatedFrom, CreatedTo: input.CreatedTo,
			Page: page, PageSize: 100, Username: input.Username, RealName: input.RealName,
			DeptId: input.DeptId, Status: input.Status,
		})
		if err != nil {
			return err
		}
		return systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantId, input.ActorUserId, input.ActorSessionVersion)
	})
	return result, err
}

// Edit 创建或更新用户
func (s *sUser) Edit(ctx context.Context, req *model.UserEditInput) error {
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	// 新建只认 id=0：负数会走到新建分支，却跳过只对 id=0 做的部门范围、字段权限和密码必填检查。
	if req.Id < 0 {
		return inputerror.New(consts.CodeParamInvalid, "user.id_invalid")
	}
	if err := ValidateAccountRemark(req.Remark); err != nil {
		return err
	}
	fieldPermissions, err := systemaccess.CurrentFieldPermissions(ctx)
	if err != nil {
		return err
	}
	if req.Id == 0 {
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
	}
	if err := phonevalidation.ValidateOptionalPhone(req.Phone); err != nil {
		return err
	}
	if err := systemaccess.ValidateAccountValidityWindow(req.ValidFrom, req.ValidUntil); err != nil {
		return err
	}
	if req.Id == 0 && req.Password == "" {
		return inputerror.New(consts.CodeParamMissing, "user.password_required_on_create")
	}
	// 修改已有账号的密码有单独的「重置密码」权限，编辑接口不处理。
	if req.Id > 0 && req.Password != "" {
		return inputerror.Invalid("user.password_use_reset")
	}
	// 新建账号的密码在开事务之前、在本租户的管理名额内哈希：名额只包住 bcrypt，等待租户授权锁和各项检查时不占名额，
	// 也不在持锁的事务里做 bcrypt。检查不通过时这次哈希作废，代价受本租户名额和接口限流约束。
	var passwordHash string
	if req.Id == 0 {
		if err := systemcredential.ValidatePassword(ctx, req.Password); err != nil {
			return err
		}
		if passwordHash, err = s.hashManagedPassword(ctx, tenantId, req.Password); err != nil {
			return err
		}
	}

	var (
		targetUserId         int64
		createdUser          bool
		accountAccessChanged bool
		invalidateSessions   bool
	)
	err = protection.GrantChange(ctx, tenantId, req.Id > 0, func(ctx context.Context, tx gdb.TX) error {
		// 编辑已有账号可能移除管理员角色、停用或改有效期，先取租户级授权锁，写入后确认还有管理员。
		// 新建账号带角色时也取同一把锁，与停用、删除其中某个角色互斥，避免各自看不到对方而放宽字段。
		var admins systemguard.TenantAdminGuard
		if req.Id > 0 {
			var guardErr error
			if admins, guardErr = systemguard.GuardTenantAdminsTx(ctx, tx, tenantId); guardErr != nil {
				return guardErr
			}
		} else if len(req.RoleIds) > 0 {
			if err := systemguard.LockTenantGrantTx(ctx, tx, tenantId); err != nil {
				return err
			}
		}
		if err := systemaccess.ValidateFieldServiceInput(ctx, "system:user", req); err != nil {
			return err
		}

		// 新建用户只能放进操作人数据范围内的部门；修改时部门要属于本租户，读出原部门、确认改了部门后再按数据范围检查。
		if req.Id == 0 {
			if err := ensureAccountDeptAssignableTx(ctx, tx, tenantId, req.DeptId); err != nil {
				return err
			}
		} else if req.DeptId > 0 {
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
			existing := []int64{}
			if req.Id > 0 {
				existing = []int64{req.Id}
			}
			if roleFields, err = systemguard.SnapshotAccountFieldsTx(ctx, tx, tenantId, existing); err != nil {
				return err
			}
		}

		if req.Id > 0 {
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

		} else {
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

			targetUserId = snowflake.GenID()
			mustChangePassword := systemconfig.Config().RuntimeBoolForTenantTx(ctx, tx, tenantId, "security.password.forceChangeOnReset", false)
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
			createdUser = true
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
			// 新账号带角色时，合并后的字段权限不能宽于操作人。已有账号写入前已确认不超出操作人，
			// 增减角色后放宽的字段同样不能宽于操作人。
			if createdUser && len(req.RoleIds) > 0 {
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
		invalidateSessions = invalidateSessions || accountAccessChanged
		if invalidateSessions {
			return systemsession.BumpAdminSessionVersionTx(ctx, tx, tenantId, targetUserId)
		}
		return nil
	})
	if err != nil {
		return err
	}

	if createdUser {
		if err := tenantruntime.Service().NotifyQuotaThreshold(ctx, tenantId, "max_users"); err != nil {
			g.Log().Warningf(ctx, "生成用户数配额通知失败 error=%s", safelog.DiagnosticError(err))
		}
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
