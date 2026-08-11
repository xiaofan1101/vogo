package service

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sRole struct{}

var roleService = &sRole{}

func Role() *sRole {
	return roleService
}

type roleProtectionState struct {
	Id         int64       `json:"id"`
	TenantId   string      `json:"tenant_id"`
	Code       string      `json:"code"`
	IsBuiltin  bool        `json:"is_builtin"`
	DataScope  int         `json:"data_scope"`
	Status     int         `json:"status"`
	ValidFrom  *gtime.Time `json:"valid_from"`
	ValidUntil *gtime.Time `json:"valid_until"`
}

func isReservedRoleCode(code string) bool {
	switch strings.TrimSpace(code) {
	case consts.RoleCodePlatformSuperAdmin, consts.RoleCodePlatformAdmin, consts.RoleCodeTenantAdmin:
		return true
	default:
		return false
	}
}

func validateRoleCreate(code string) error {
	if isReservedRoleCode(code) {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "系统内置角色编码不能手动创建")
	}
	return nil
}

func validateRoleUpdate(current roleProtectionState, code string, dataScope, status int, validFrom, validUntil *gtime.Time) error {
	code = strings.TrimSpace(code)
	if current.IsBuiltin && code != current.Code {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "系统内置角色编码不能修改")
	}
	if !current.IsBuiltin && isReservedRoleCode(code) {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "角色编码为系统保留编码")
	}
	if current.Code == consts.RoleCodePlatformSuperAdmin {
		if current.TenantId != consts.DefaultTenantId {
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "平台超级管理员角色只能属于 default 租户")
		}
		if dataScope != DataScopeAll || status != consts.StatusEnabled || validFrom != nil || validUntil != nil {
			return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "平台超级管理员角色必须拥有全部数据权限并永久启用")
		}
	}
	return nil
}

func validateRoleDelete(current roleProtectionState) error {
	if current.IsBuiltin {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "系统内置角色不能删除")
	}
	return nil
}

func loadRoleProtectionState(ctx context.Context, tenantId string, roleId int64, lock bool) (roleProtectionState, error) {
	var state roleProtectionState
	model := dao.AdminRole.Ctx(ctx).
		Fields("id, tenant_id, code, is_builtin, data_scope, status, valid_from, valid_until").
		Where(do.AdminRole{Id: roleId, TenantId: tenantId})
	if lock {
		model = model.LockUpdate()
	}
	if err := model.Scan(&state); err != nil {
		return roleProtectionState{}, err
	}
	if state.Id == 0 {
		return roleProtectionState{}, gerror.NewCode(gcode.New(consts.CodeError, "", nil), "角色不存在")
	}
	return state, nil
}

func applyRoleEffectiveStatusFilter(model *gdb.Model, status string) *gdb.Model {
	switch status {
	case AccountEffectiveStatusActive:
		return model.
			Where("r.status", consts.StatusEnabled).
			Where("(r.valid_from IS NULL OR r.valid_from <= NOW())").
			Where("(r.valid_until IS NULL OR r.valid_until >= NOW())")
	case AccountEffectiveStatusNotStarted:
		return model.
			Where("r.status", consts.StatusEnabled).
			Where("r.valid_from > NOW()")
	case AccountEffectiveStatusExpired:
		return model.
			Where("r.status", consts.StatusEnabled).
			Where("r.valid_until < NOW()")
	case AccountEffectiveStatusDisabled:
		return model.Where("r.status <> ?", consts.StatusEnabled)
	default:
		return model
	}
}

// List 获取角色分页列表
func (s *sRole) List(ctx context.Context, req *v1.RoleListReq) (*v1.RoleListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	buildModel := func() *gdb.Model {
		model := dao.AdminRole.Ctx(ctx).
			As("r").
			Where("r.tenant_id", tenantId)
		if req.Name != "" {
			model = model.Where("r.name ILIKE ?", "%"+req.Name+"%")
		}
		if req.Status > 0 {
			model = model.Where("r.status", req.Status)
		}
		return applyRoleEffectiveStatusFilter(model, req.EffectiveStatus)
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var result []v1.RoleItem
	if err := buildModel().
		Fields("r.id, r.name, r.code, r.is_builtin, r.data_scope, r.field_permissions, r.valid_from, r.valid_until, r.status, r.sort, r.remark, r.created_at").
		Order("r.sort ASC, r.id ASC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.RoleItem{}
	}
	now := time.Now()
	for i := range result {
		result[i].EffectiveStatus = RoleEffectiveStatusAt(
			now,
			result[i].Status,
			result[i].ValidFrom,
			result[i].ValidUntil,
		)
		deptIds, err := loadRoleDeptIds(ctx, tenantId, result[i].Id)
		if err != nil {
			return nil, err
		}
		result[i].DeptIds = stringifyInt64Slice(deptIds)
	}

	return &v1.RoleListRes{Items: result, Total: total}, nil
}

// Edit 创建或更新角色
func (s *sRole) Edit(ctx context.Context, req *v1.RoleEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	var validFrom, validUntil *time.Time
	if req.ValidFrom != nil {
		value := req.ValidFrom.Time
		validFrom = &value
	}
	if req.ValidUntil != nil {
		value := req.ValidUntil.Time
		validUntil = &value
	}
	if err := validateRoleValidityWindow(validFrom, validUntil); err != nil {
		return err
	}

	var roleId int64

	if req.MenuIds != nil {
		if err := ensureTenantMenuIdsAssignable(ctx, tenantId, req.MenuIds); err != nil {
			return err
		}
	}
	if err := ensureRoleDataScopeAssignable(ctx, req.DataScope, req.DeptIds); err != nil {
		return err
	}
	if req.DeptIds != nil {
		if err := ensureTenantDeptIdsAssignable(ctx, tenantId, req.DeptIds); err != nil {
			return err
		}
	}

	if req.Id > 0 {
		roleId = req.Id
		current, err := loadRoleProtectionState(ctx, tenantId, req.Id, true)
		if err != nil {
			return err
		}
		if err = validateRoleUpdate(current, req.Code, req.DataScope, req.Status, req.ValidFrom, req.ValidUntil); err != nil {
			return err
		}
		_, err = dao.AdminRole.Ctx(ctx).
			Where(do.AdminRole{Id: req.Id, TenantId: tenantId}).
			Data(do.AdminRole{
				Name:             req.Name,
				Code:             req.Code,
				DataScope:        req.DataScope,
				FieldPermissions: gjson.New(req.FieldPermissions),
				Status:           req.Status,
				Sort:             req.Sort,
				Remark:           req.Remark,
				UpdatedBy:        userId,
			}).
			Update()
		if err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).
			Where(do.AdminRole{Id: req.Id, TenantId: tenantId}).
			Data(struct {
				ValidFrom  any `orm:"valid_from"`
				ValidUntil any `orm:"valid_until"`
			}{ValidFrom: req.ValidFrom, ValidUntil: req.ValidUntil}).
			Update(); err != nil {
			return err
		}
	} else {
		if err := validateRoleCreate(req.Code); err != nil {
			return err
		}
		roleId = utility.GenID()
		_, err := dao.AdminRole.Ctx(ctx).Data(do.AdminRole{
			Id:               roleId,
			TenantId:         tenantId,
			Name:             req.Name,
			Code:             req.Code,
			DataScope:        req.DataScope,
			FieldPermissions: gjson.New(req.FieldPermissions),
			ValidFrom:        req.ValidFrom,
			ValidUntil:       req.ValidUntil,
			Status:           req.Status,
			Sort:             req.Sort,
			Remark:           req.Remark,
			CreatedBy:        userId,
		}).Insert()
		if err != nil {
			return err
		}
	}

	// 更新角色菜单关联
	if req.MenuIds != nil {
		if _, err := dao.AdminRoleMenu.Ctx(ctx).
			Where(do.AdminRoleMenu{RoleId: roleId, TenantId: tenantId}).
			Delete(); err != nil {
			return err
		}

		for _, menuId := range req.MenuIds {
			if _, err := dao.AdminRoleMenu.Ctx(ctx).Data(do.AdminRoleMenu{
				Id:       utility.GenID(),
				TenantId: tenantId,
				RoleId:   roleId,
				MenuId:   menuId,
			}).Insert(); err != nil {
				return err
			}
		}
	}
	if req.DeptIds != nil {
		if err := replaceRoleDeptIds(ctx, tenantId, roleId, req.DeptIds, userId); err != nil {
			return err
		}
	}

	return nil
}

// CurrentFieldPermissions returns the sensitive user fields visible to the current operator.
func (s *sRole) CurrentFieldPermissions(ctx context.Context) (fieldPermissionSet, error) {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	roleIds, err := roleIdsForUser(ctx, tenantId, userId)
	if err != nil || len(roleIds) == 0 {
		return fieldPermissionSet{}, err
	}
	roleCodes, err := roleCodesForIds(ctx, tenantId, roleIds)
	if err != nil {
		return nil, err
	}
	if hasPlatformSuperRoleCode(tenantId, roleCodes) {
		return newFieldPermissionSet([]string{"*"}), nil
	}

	values, err := dao.AdminRole.Ctx(ctx).
		Fields("field_permissions").
		Where(do.AdminRole{TenantId: tenantId, Status: 1}).
		WhereIn("id", roleIds).
		Array()
	if err != nil {
		return nil, err
	}
	permissions := make([]string, 0)
	for _, value := range values {
		for _, item := range gjson.New(value.String()).Array() {
			if permission := gconv.String(item); permission != "" {
				permissions = append(permissions, permission)
			}
		}
	}
	return newFieldPermissionSet(permissions), nil
}

// Delete 删除角色
func (s *sRole) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()

	for _, id := range ids {
		current, err := loadRoleProtectionState(ctx, tenantId, id, true)
		if err != nil {
			return err
		}
		if err = validateRoleDelete(current); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).
			Where(do.AdminRole{Id: id, TenantId: tenantId}).
			Data(do.AdminRole{DeletedBy: userId}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.AdminRole.Ctx(ctx).
			Where(do.AdminRole{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
			return err
		}
		_, _ = dao.AdminRoleMenu.Ctx(ctx).Where(do.AdminRoleMenu{RoleId: id, TenantId: tenantId}).Delete()
		_, _ = dao.AdminRoleDept.Ctx(ctx).Where(do.AdminRoleDept{RoleId: id, TenantId: tenantId}).Delete()
		_, _ = dao.AdminUserRole.Ctx(ctx).Where(do.AdminUserRole{RoleId: id, TenantId: tenantId}).Delete()
	}
	return nil
}

// SetStatus 修改角色状态
func (s *sRole) SetStatus(ctx context.Context, id int64, status int) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()

	current, err := loadRoleProtectionState(ctx, tenantId, id, true)
	if err != nil {
		return err
	}
	if err = validateRoleUpdate(current, current.Code, current.DataScope, status, current.ValidFrom, current.ValidUntil); err != nil {
		return err
	}

	_, err = dao.AdminRole.Ctx(ctx).
		Where(do.AdminRole{Id: id, TenantId: tenantId}).
		Data(do.AdminRole{Status: status, UpdatedBy: userId}).
		Update()
	return err
}

// GetMenuIds 获取角色关联的菜单ID列表
func (s *sRole) GetMenuIds(ctx context.Context, roleId int64) ([]int64, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	menuVals, err := dao.AdminRoleMenu.Ctx(ctx).
		Fields("menu_id").
		Where(do.AdminRoleMenu{RoleId: roleId, TenantId: tenantId}).
		Array()
	if err != nil {
		return nil, err
	}
	menuIds := make([]int64, 0, len(menuVals))
	for _, v := range menuVals {
		menuIds = append(menuIds, v.Int64())
	}
	return menuIds, nil
}
