package role

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	systemaccess "vogo/internal/service/system/access"
	systemguard "vogo/internal/service/system/guard"
	systemopenapi "vogo/internal/service/system/openapi"
	"vogo/internal/service/system/protection"
	"vogo/utility/batchids"
	"vogo/utility/snowflake"
)

type Service struct{}

func New() *Service { return &Service{} }

type RoleProtectionState struct {
	Id         int64       `json:"id"`
	TenantId   string      `json:"tenant_id"`
	Code       string      `json:"code"`
	IsBuiltin  bool        `json:"is_builtin"`
	DataScope  int         `json:"data_scope"`
	Status     int         `json:"status"`
	ValidFrom  *gtime.Time `json:"valid_from"`
	ValidUntil *gtime.Time `json:"valid_until"`
	Name       string      `json:"name"`
	Remark     string      `json:"remark"`
}

func IsReservedRoleCode(code string) bool {
	switch strings.TrimSpace(code) {
	case consts.RoleCodePlatformSuperAdmin, consts.RoleCodePlatformAdmin, consts.RoleCodeTenantAdmin:
		return true
	default:
		return false
	}
}

func ValidateRoleCreate(code string) error {
	if IsReservedRoleCode(code) {
		return inputerror.New(consts.CodeNoPermission, "role.builtin_code_create_denied")
	}
	return nil
}

func ValidateRoleUpdate(current RoleProtectionState, code string, dataScope, status int, validFrom, validUntil *gtime.Time) error {
	code = strings.TrimSpace(code)
	if current.IsBuiltin && code != current.Code {
		return inputerror.New(consts.CodeNoPermission, "role.builtin_code_change_denied")
	}
	if !current.IsBuiltin && IsReservedRoleCode(code) {
		return inputerror.New(consts.CodeNoPermission, "role.code_reserved")
	}
	// 内置角色停用或过期会让管理员失去登录管理的能力。
	if current.IsBuiltin && (status != consts.StatusEnabled || validFrom != nil || validUntil != nil) {
		return inputerror.New(consts.CodeNoPermission, "role.builtin_must_stay_enabled")
	}
	// 租户里没有平台超级管理员兜底，租户管理员角色缩小数据范围后就没人能再放宽。
	if current.IsBuiltin && current.Code == consts.RoleCodeTenantAdmin && dataScope != systemaccess.DataScopeAll {
		return inputerror.New(consts.CodeNoPermission, "role.tenant_admin_all_data")
	}
	if current.Code == consts.RoleCodePlatformSuperAdmin {
		if current.TenantId != consts.DefaultTenantId {
			return inputerror.New(consts.CodeNoPermission, "role.super_admin_default_tenant")
		}
		if dataScope != systemaccess.DataScopeAll || status != consts.StatusEnabled || validFrom != nil || validUntil != nil {
			return inputerror.New(consts.CodeNoPermission, "role.super_admin_all_data")
		}
	}
	return nil
}

func ValidateRoleDelete(current RoleProtectionState) error {
	if current.IsBuiltin {
		return inputerror.New(consts.CodeNoPermission, "role.builtin_delete_denied")
	}
	return nil
}

func LoadRoleProtectionStateTx(ctx context.Context, tx gdb.TX, tenantId string, roleId int64) (RoleProtectionState, error) {
	var state RoleProtectionState
	model := dao.AdminRole.Ctx(ctx).TX(tx).
		Fields("id, tenant_id, code, is_builtin, data_scope, status, valid_from, valid_until, name, remark").
		Where(do.AdminRole{Id: roleId, TenantId: tenantId}).
		LockUpdate()
	if err := model.Scan(&state); err != nil && !pgmodel.IsNoRows(err) {
		return RoleProtectionState{}, err
	}
	if state.Id == 0 {
		return RoleProtectionState{}, inputerror.Invalid("role.not_found")
	}
	return state, nil
}

// List 获取角色分页列表
func (s *Service) List(ctx context.Context, req *model.RoleListInput) (*model.RoleListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantID(ctx)

	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "role", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.AdminRole.Ctx(ctx).
			As("r").
			Where("r.tenant_id", tenantId)
		if req.Name != "" {
			condition, args := fieldpolicy.TranslatedKeywordSQL(ctx, "r.name", i18n.SeedKeys("role"), req.Name)
			model = model.Where(condition, args...)
		}
		if req.Status > 0 {
			model = model.Where("r.status", req.Status)
		}
		model = createdRange.Apply(model, "r.created_at")
		if req.Code != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "r.code ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(req.Code)))
		}
		if req.DataScope > 0 {
			model = model.Where("r.data_scope", req.DataScope)
		}
		return model
	}

	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var result []model.RoleItem
	if err := buildModel().
		Fields("r.id, r.name, r.code, r.is_builtin, r.data_scope, r.field_permissions, r.api_permissions, r.valid_from, r.valid_until, r.status, r.sort, r.remark, r.created_by, r.updated_by, r.created_at, r.updated_at").
		Order(listfilter.Order(ctx, "role", "r.", "r.sort ASC, r.id ASC")).
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []model.RoleItem{}
	}
	for i := range result {
		deptIds, err := systemaccess.LoadRoleDeptIds(ctx, tenantId, result[i].Id)
		if err != nil {
			return nil, err
		}
		result[i].DeptIds = batchids.Strings(deptIds)
	}
	if err := audituser.Fill(ctx, tenantId, result, func(item *model.RoleItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return &model.RoleListOutput{Items: result, Total: total}, nil
}

// Create 新增角色
func (s *Service) Create(ctx context.Context, req *model.RoleCreateInput) error {
	if req.CatalogVersion != "" {
		if err := operlog.Require(ctx); err != nil {
			return err
		}
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	var validFrom, validUntil *time.Time
	if req.ValidFrom != nil {
		value := req.ValidFrom.Time
		validFrom = &value
	}
	if req.ValidUntil != nil {
		value := req.ValidUntil.Time
		validUntil = &value
	}
	if err := systemaccess.ValidateRoleValidityWindow(validFrom, validUntil); err != nil {
		return err
	}
	if err := systemopenapi.ValidateOpenAPIPermissions(req.APIPermissions); err != nil {
		return err
	}
	if err := systemaccess.ValidateFieldPermissionCodes(req.FieldPermissions); err != nil {
		return err
	}
	if err := systemaccess.EnsureRoleDeptIdsWithinLimit(req.DeptIds); err != nil {
		return err
	}

	if err := ValidateRoleCreate(req.Code); err != nil {
		return err
	}
	if systemaccess.HasFieldPermissionWildcard(req.FieldPermissions) {
		return systemaccess.FieldPermissionInputError("role.wildcard_field_super_admin_only")
	}

	return protection.GrantChange(ctx, tenantId, false, func(ctx context.Context, tx gdb.TX) error {

		// 先用一条查询确认部门都属于本租户，再按操作人范围展开下级检查。
		if req.DeptIds != nil {
			if err := systemaccess.EnsureTenantDeptIdsAssignableTx(ctx, tx, tenantId, req.DeptIds); err != nil {
				return err
			}
		}
		if err := systemguard.EnsureRoleDataScopeChangeAssignable(ctx, nil, req.DataScope, req.DeptIds); err != nil {
			return err
		}
		duplicate, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantId, Code: req.Code}).Count()
		if err != nil {
			return err
		}
		if duplicate > 0 {
			return inputerror.Invalid("role.code_exists")
		}
		if req.APIPermissions != nil {
			if err := systemopenapi.ValidateNewManagedAPIGrants(ctx, tx, nil, req.APIPermissions); err != nil {
				return err
			}
		}
		if req.MenuIds != nil {
			var err error
			req.MenuIds, err = normalizeRoleMenuIdsTx(ctx, tx, tenantId, req.MenuIds)
			if err != nil {
				return err
			}

			if err = systemguard.EnsureMenusGrantableTx(ctx, tx, tenantId, systemguard.AddedInt64s(req.MenuIds, nil)); err != nil {
				return err
			}
		}
		if req.CatalogVersion != "" || req.FieldPermissions != nil || req.APIPermissions != nil || req.MenuIds != nil {
			catalog, err := rolePermissionCatalogTx(ctx, tx, tenantId)
			if err != nil {
				return err
			}
			if req.CatalogVersion != "" && catalog.CatalogVersion != req.CatalogVersion {
				return permissionConflict()
			}
			if err := validateWorkspaceGrants(catalog, nil, req); err != nil {
				return err
			}
		}

		// 新建角色没写规则的字段按字段默认模式授出，每个字段都不能宽于操作人。
		if err := systemguard.EnsureRoleFieldsWithinActorTx(ctx, tx, tenantId, req.FieldPermissions); err != nil {
			return err
		}

		if req.MenuIds != nil {
			if err := systemaccess.EnsureTenantMenuIdsAssignableTx(ctx, tx, tenantId, req.MenuIds); err != nil {
				return err
			}
		}

		position, orderErr := pgmodel.ManualOrder(dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantId}), req.Sort, true, 0)
		if orderErr != nil {
			return orderErr
		}
		roleId := snowflake.GenID()
		if _, err := dao.AdminRole.Ctx(ctx).TX(tx).Data(do.AdminRole{
			Id:               roleId,
			TenantId:         tenantId,
			Name:             req.Name,
			Code:             req.Code,
			DataScope:        req.DataScope,
			FieldPermissions: optionalPermissionJSON(req.FieldPermissions),
			ApiPermissions:   optionalPermissionJSON(req.APIPermissions),
			ValidFrom:        req.ValidFrom,
			ValidUntil:       req.ValidUntil,
			Status:           req.Status,
			Sort:             position,
			Remark:           req.Remark,
			CreatedBy:        userId,
		}).Insert(); err != nil {
			return err
		}

		if req.MenuIds != nil {
			for _, menuId := range batchids.UniqueInt64s(req.MenuIds) {
				if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{
					Id:       snowflake.GenID(),
					TenantId: tenantId,
					RoleId:   roleId,
					MenuId:   menuId,
				}).Insert(); err != nil {
					return err
				}
			}
		}
		if req.DeptIds != nil {
			if err := systemaccess.ReplaceRoleDeptIdsTx(ctx, tx, tenantId, roleId, req.DeptIds, userId); err != nil {
				return err
			}
		}
		if req.CatalogVersion != "" {
			after, err := LoadRolePermissionSnapshotTx(ctx, tx, tenantId, roleId, false)
			if err != nil {
				return err
			}
			// 请求成功后将完整权限快照写入操作日志。
			operlog.Record(ctx, "role", "create", strconv.FormatInt(roleId, 10), nil, after)
			return nil
		}
		return nil
	})
}

// Update 修改角色
func (s *Service) Update(ctx context.Context, req *model.RoleUpdateInput) error {
	if req.Id <= 0 {
		return inputerror.Invalid("common.id_required")
	}
	if req.CatalogVersion != "" {
		if err := operlog.Require(ctx); err != nil {
			return err
		}
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID
	var validFrom, validUntil *time.Time
	if req.ValidFrom != nil {
		value := req.ValidFrom.Time
		validFrom = &value
	}
	if req.ValidUntil != nil {
		value := req.ValidUntil.Time
		validUntil = &value
	}
	if err := systemaccess.ValidateRoleValidityWindow(validFrom, validUntil); err != nil {
		return err
	}
	if err := systemopenapi.ValidateOpenAPIPermissions(req.APIPermissions); err != nil {
		return err
	}
	if err := systemaccess.ValidateFieldPermissionCodes(req.FieldPermissions); err != nil {
		return err
	}
	if err := systemaccess.EnsureRoleDeptIdsWithinLimit(req.DeptIds); err != nil {
		return err
	}

	return protection.GrantChange(ctx, tenantId, true, func(ctx context.Context, tx gdb.TX) error {
		var before *model.RolePermissionSnapshot

		var err error
		before, err = LoadRolePermissionSnapshotTx(ctx, tx, tenantId, req.Id, true)
		if err != nil {
			return err
		}
		if req.Version != "" && req.Version != before.Version {
			return permissionConflict()
		}
		if err := systemguard.EnsureBuiltinAdminRolesManageableTx(ctx, tx, tenantId, userId, []int64{req.Id}); err != nil {
			return err
		}

		// 先用一条查询确认部门都属于本租户，再按操作人范围展开下级检查。
		if req.DeptIds != nil {
			if err := systemaccess.EnsureTenantDeptIdsAssignableTx(ctx, tx, tenantId, req.DeptIds); err != nil {
				return err
			}
		}
		if err := systemguard.EnsureRoleDataScopeChangeAssignable(ctx, before, req.DataScope, req.DeptIds); err != nil {
			return err
		}
		duplicate, err := dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantId, Code: req.Code}).WhereNot("id", req.Id).Count()
		if err != nil {
			return err
		}
		if duplicate > 0 {
			return inputerror.Invalid("role.code_exists")
		}
		if req.APIPermissions != nil {
			if err := systemopenapi.ValidateNewManagedAPIGrants(ctx, tx, before, req.APIPermissions); err != nil {
				return err
			}
		}
		if req.MenuIds != nil {
			var err error
			req.MenuIds, err = normalizeRoleMenuIdsTx(ctx, tx, tenantId, req.MenuIds)
			if err != nil {
				return err
			}
			currentMenuIds := gconv.Int64s(before.MenuIds)
			if err = systemguard.EnsureMenusGrantableTx(ctx, tx, tenantId, systemguard.AddedInt64s(req.MenuIds, currentMenuIds)); err != nil {
				return err
			}
			// 租户管理员角色的菜单随套餐同步；移除后租户里没人能再加回来。
			if before.Role.IsBuiltin && before.Role.Code == consts.RoleCodeTenantAdmin && len(systemguard.AddedInt64s(currentMenuIds, req.MenuIds)) > 0 {
				return inputerror.New(consts.CodeNoPermission, "role.tenant_admin_menus_fixed")
			}
		}
		if req.CatalogVersion != "" || req.FieldPermissions != nil || req.APIPermissions != nil || req.MenuIds != nil {
			catalog, err := rolePermissionCatalogTx(ctx, tx, tenantId)
			if err != nil {
				return err
			}
			if req.CatalogVersion != "" && catalog.CatalogVersion != req.CatalogVersion {
				return permissionConflict()
			}
			if err := validateWorkspaceGrants(catalog, before, &req.RoleCreateInput); err != nil {
				return err
			}
		}
		if req.FieldPermissions != nil {
			if err := systemguard.EnsureRoleFieldEditWithinActorTx(ctx, tx, tenantId, before.Role.FieldPermissions, req.FieldPermissions); err != nil {
				return err
			}
		}
		if req.MenuIds != nil {
			if err := systemaccess.EnsureTenantMenuIdsAssignableTx(ctx, tx, tenantId, req.MenuIds); err != nil {
				return err
			}
		}

		// 操作人的数据范围和字段上限在写入前读取：操作人自己也可能是这个角色的成员。
		actorScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		// 被身份源映射的角色会授给映射命中的所有账号，扩大它需要全部数据范围。
		if roleEditExpandsGrants(before, req) {
			if err := ensureMappedRolesExpandableTx(ctx, tx, tenantId, []int64{req.Id}, actorScope); err != nil {
				return err
			}
		}
		// 重新启用、延长有效期或提前生效等于重新授出这个角色，按授予角色的规则检查保存后的内容。
		if systemguard.RoleGainsEffectiveTime(before.Role.Status, before.Role.ValidFrom, before.Role.ValidUntil, req.Status, req.ValidFrom, req.ValidUntil) {
			if err := systemguard.EnsureRoleGrantsWithinActorTx(ctx, tx, tenantId, systemguard.RoleGrantsAfterEdit(before, req)); err != nil {
				return err
			}
		}
		// 停用、缩短有效期或推迟生效会让角色在将来某时刻失效，按停用检查成员放宽的字段。
		if systemguard.RoleLosesEffectiveTime(before.Role.Status, before.Role.ValidFrom, before.Role.ValidUntil, req.Status, req.ValidFrom, req.ValidUntil) {
			if err := systemguard.EnsureRolesRetirementWithinActorTx(ctx, tx, tenantId, []int64{req.Id}); err != nil {
				return err
			}
		}
		var memberFields *systemguard.MemberFieldSnapshot
		if systemguard.RoleEditMayLoosenMembers(before, req) {
			if memberFields, err = systemguard.SnapshotRoleMemberFieldsTx(ctx, tx, tenantId, []int64{req.Id}); err != nil {
				return err
			}
		}

		position, orderErr := pgmodel.ManualOrder(dao.AdminRole.Ctx(ctx).TX(tx).Where(do.AdminRole{TenantId: tenantId}), req.Sort, false, 0)
		if orderErr != nil {
			return orderErr
		}
		roleId := req.Id

		current, err := LoadRoleProtectionStateTx(ctx, tx, tenantId, req.Id)
		if err != nil {
			return err
		}
		if current.TenantId == consts.DefaultTenantId && current.Code == consts.RoleCodePlatformSuperAdmin {
			ids, err := systemaccess.RoleIdsForUserTx(ctx, tx, tenantId, userId)
			if err != nil {
				return err
			}
			codes, err := systemaccess.RoleCodesForIdsTx(ctx, tx, tenantId, ids)
			if err != nil {
				return err
			}
			if !systemaccess.HasPlatformSuperRoleCode(tenantId, codes) {
				return systemaccess.FieldPermissionInputError("role.super_admin_configure_only")
			}
		}
		if err = ValidateRoleUpdate(current, req.Code, req.DataScope, req.Status, req.ValidFrom, req.ValidUntil); err != nil {
			return err
		}
		if systemaccess.HasFieldPermissionWildcard(req.FieldPermissions) &&
			!(current.TenantId == consts.DefaultTenantId && current.Code == consts.RoleCodePlatformSuperAdmin) {
			return systemaccess.FieldPermissionInputError("role.wildcard_field_super_admin_only")
		}
		// 任何改动都可能是先剥权再接管的第一步：改动前的角色和成员都要在操作人范围内。
		if err = systemguard.EnsureRoleManageableTx(ctx, tx, tenantId, req.Id, actorScope); err != nil {
			return err
		}
		result, err := dao.AdminRole.Ctx(ctx).TX(tx).
			Where(do.AdminRole{Id: req.Id, TenantId: tenantId}).
			Data(do.AdminRole{
				Name:             i18n.KeepSeedKey(current.Name, req.Name),
				Code:             req.Code,
				DataScope:        req.DataScope,
				FieldPermissions: optionalPermissionJSON(req.FieldPermissions),
				ApiPermissions:   optionalPermissionJSON(req.APIPermissions),
				Status:           req.Status,
				Sort:             position,
				Remark:           i18n.KeepSeedKey(current.Remark, req.Remark),
				UpdatedBy:        userId,
			}).
			Update()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			return inputerror.Invalid("role.changed")
		}
		if _, err = dao.AdminRole.Ctx(ctx).TX(tx).
			Where(do.AdminRole{Id: req.Id, TenantId: tenantId}).
			Data(struct {
				ValidFrom  any `orm:"valid_from"`
				ValidUntil any `orm:"valid_until"`
			}{ValidFrom: req.ValidFrom, ValidUntil: req.ValidUntil}).
			Update(); err != nil {
			return err
		}

		if req.MenuIds != nil {
			if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).
				Where(do.AdminRoleMenu{RoleId: roleId, TenantId: tenantId}).
				Delete(); err != nil {
				return err
			}
			for _, menuId := range batchids.UniqueInt64s(req.MenuIds) {
				if _, err := dao.AdminRoleMenu.Ctx(ctx).TX(tx).Data(do.AdminRoleMenu{
					Id:       snowflake.GenID(),
					TenantId: tenantId,
					RoleId:   roleId,
					MenuId:   menuId,
				}).Insert(); err != nil {
					return err
				}
			}
		}
		if req.DeptIds != nil {
			if err := systemaccess.ReplaceRoleDeptIdsTx(ctx, tx, tenantId, roleId, req.DeptIds, userId); err != nil {
				return err
			}
		}
		if err := systemguard.EnsureFieldLoosenWithinActorTx(ctx, tx, tenantId, memberFields); err != nil {
			return err
		}
		if req.CatalogVersion != "" {
			after, err := LoadRolePermissionSnapshotTx(ctx, tx, tenantId, roleId, false)
			if err != nil {
				return err
			}
			// 请求成功后将完整权限快照写入操作日志。
			operlog.Record(ctx, "role", "permissions", strconv.FormatInt(roleId, 10), before, after)
			return nil
		}
		return nil
	})
}

// Delete 删除角色
func (s *Service) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	return protection.GrantChange(ctx, tenantId, true, func(ctx context.Context, tx gdb.TX) error {
		// 操作人的数据范围和字段上限在写入前读取：操作人自己也可能是这些角色的成员。
		// 先检查全部角色再删除：删掉前一个角色可能改变操作人自己的权限。
		actorScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		ids = batchids.UniqueInt64s(ids)
		for _, id := range ids {
			current, err := LoadRoleProtectionStateTx(ctx, tx, tenantId, id)
			if err != nil {
				return err
			}
			if err = ValidateRoleDelete(current); err != nil {
				return err
			}
			if err = systemguard.EnsureRoleManageableTx(ctx, tx, tenantId, id, actorScope); err != nil {
				return err
			}
			// 用户角色、角色菜单、角色数据范围随角色一起删除、一起恢复，不算引用；身份源映射和目录派生授权是历史引用，
			// 流程发起角色和开放 API 令牌的角色是可撤销授权（都只对未删除的角色生效，角色恢复后重新生效），也不拦。
			// 拦的是代码生成的模块等以强关系引用角色的数据。
			if err = relations.RestrictDeletedDataChildrenTx(ctx, tx, "admin_role", id); err != nil {
				return err
			}
		}
		// 删除角色会放宽成员的字段权限，放宽后的字段不能超出操作人自己的。
		if err := systemguard.EnsureRolesRetirementWithinActorTx(ctx, tx, tenantId, ids); err != nil {
			return err
		}
		for _, id := range ids {
			batchID := snowflake.GenID()
			if err := relations.SoftDeletePermissionRelationsTx(ctx, tx, tenantId, "admin_role", id, userId, batchID); err != nil {
				return err
			}
			if _, err = dao.AdminRole.Ctx(ctx).TX(tx).
				Where(do.AdminRole{Id: id, TenantId: tenantId}).
				Data(do.AdminRole{DeletedBy: userId, DeleteBatchId: batchID}).
				Update(); err != nil {
				return err
			}
			result, err := dao.AdminRole.Ctx(ctx).TX(tx).
				Where(do.AdminRole{Id: id, TenantId: tenantId}).
				Delete()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return inputerror.Invalid("role.changed")
			}
		}
		return nil
	})
}

// SetStatus 修改角色状态
func (s *Service) SetStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.New(consts.CodeParamInvalid, "role.status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	requestContext := bizctx.Current(ctx)
	tenantId := requestContext.TenantID
	userId := requestContext.UserID

	return protection.GrantChange(ctx, tenantId, true, func(ctx context.Context, tx gdb.TX) error {
		// 操作人的数据范围和字段上限在写入前读取：操作人自己也可能是这些角色的成员。
		// 先检查全部角色再修改：改掉前一个角色可能改变操作人自己的权限。
		actorScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		changed := make([]int64, 0, len(ids))
		for _, id := range ids {
			current, err := LoadRoleProtectionStateTx(ctx, tx, tenantId, id)
			if err != nil {
				return err
			}
			if current.TenantId == consts.DefaultTenantId && current.Code == consts.RoleCodePlatformSuperAdmin {
				ids, err := systemaccess.RoleIdsForUserTx(ctx, tx, tenantId, userId)
				if err != nil {
					return err
				}
				codes, err := systemaccess.RoleCodesForIdsTx(ctx, tx, tenantId, ids)
				if err != nil {
					return err
				}
				if !systemaccess.HasPlatformSuperRoleCode(tenantId, codes) {
					return systemaccess.FieldPermissionInputError("role.super_admin_configure_only")
				}
			}
			if err = systemguard.EnsureBuiltinAdminRolesManageableTx(ctx, tx, tenantId, userId, []int64{id}); err != nil {
				return err
			}
			if err = ValidateRoleUpdate(current, current.Code, current.DataScope, status, current.ValidFrom, current.ValidUntil); err != nil {
				return err
			}
			// 重新启用等于重新授出这个角色；停用则可能是先剥权再接管的第一步：两种都要角色和成员在操作人范围内。
			if current.Status != status {
				if err = systemguard.EnsureRoleManageableTx(ctx, tx, tenantId, id, actorScope); err != nil {
					return err
				}
				// 被身份源映射的角色重新启用会授给映射命中的所有账号，需要全部数据范围。
				if systemguard.RoleGainsEffectiveTime(current.Status, current.ValidFrom, current.ValidUntil, status, current.ValidFrom, current.ValidUntil) {
					if err = ensureMappedRolesExpandableTx(ctx, tx, tenantId, []int64{id}, actorScope); err != nil {
						return err
					}
				}
				changed = append(changed, id)
			}
		}
		// 停用角色会放宽成员的字段权限，放宽后的字段不能超出操作人自己的。
		if status == consts.StatusDisabled {
			if err := systemguard.EnsureRolesRetirementWithinActorTx(ctx, tx, tenantId, changed); err != nil {
				return err
			}
		}
		for _, id := range ids {
			result, err := dao.AdminRole.Ctx(ctx).TX(tx).
				Where(do.AdminRole{Id: id, TenantId: tenantId}).
				Data(do.AdminRole{Status: status, UpdatedBy: userId}).
				Update()
			if err != nil {
				return err
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return inputerror.Invalid("role.changed")
			}
		}
		return nil
	})
}
