package user

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	systemauditlog "vogo/internal/service/system/auditlog"
	systemcsvio "vogo/internal/service/system/csvio"
	systemguard "vogo/internal/service/system/guard"
	systemsession "vogo/internal/service/system/session"
	"vogo/utility/batchids"
)

// List 获取用户分页列表
func (s *UserService) List(ctx context.Context, req *model.UserListInput) (*model.UserListOutput, error) {
	tenantId := bizctx.TenantID(ctx)
	var result *model.UserListOutput
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		result, err = s.listTx(ctx, tx, tenantId, req)
		return err
	})
	return result, err
}

func (s *UserService) listTx(ctx context.Context, tx gdb.TX, tenantId string, req *model.UserListInput) (*model.UserListOutput, error) {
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

func (s *UserService) ExportCSV(ctx context.Context, input model.UserCSVExportInput) (*systemcsvio.CSVDownload, int64, error) {
	return systemaccess.PrepareFieldCSVDownload(ctx, "system:user", func(writer *systemcsvio.CsvDownloadWriter) error {
		if err := writer.WriteHeader("user", systemaccess.ExportFieldColumns["user"]); err != nil {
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
					writer.ValueName("gender", strconv.Itoa(item.Gender)), names.deptPath[item.DeptId], names.codes(names.postCode, parseInt64CSV(item.PostIds)),
					names.codes(names.roleCode, parseInt64CSV(strings.Join(item.RoleIds, ","))), formatOptionalGTime(item.ValidFrom), formatOptionalGTime(item.ValidUntil),
					writer.ValueName("enabled", strconv.Itoa(item.Status)),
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

func (s *UserService) ExportCSVPage(ctx context.Context, input model.UserCSVExportInput, page int) (*model.UserListOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var result *model.UserListOutput
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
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
