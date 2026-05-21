package service

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sRole struct{}

var roleService = &sRole{}

func Role() *sRole {
	return roleService
}

// List 获取角色分页列表
func (s *sRole) List(ctx context.Context, req *v1.RoleListReq) (*v1.RoleListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	where := "tenant_id = $1 AND deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Name != "" {
		where += fmt.Sprintf(" AND name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM admin_role WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT id, name, code, data_scope, status, sort, remark, created_at FROM admin_role WHERE %s ORDER BY sort ASC, id ASC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.RoleItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.RoleItem{}
	}
	for i := range result {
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
	now := time.Now().Format("2006-01-02 15:04:05")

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
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE admin_role SET name=$1, code=$2, data_scope=$3, status=$4, sort=$5, remark=$6, updated_by=$7, updated_at=$8 WHERE id=$9 AND tenant_id=$10 AND deleted_at IS NULL`,
			req.Name, req.Code, req.DataScope, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		if err != nil {
			return err
		}
	} else {
		roleId = utility.GenID()
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`INSERT INTO admin_role (id, tenant_id, name, code, data_scope, status, sort, remark, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			roleId, tenantId, req.Name, req.Code, req.DataScope, req.Status, req.Sort, req.Remark, userId, now,
		)
		if err != nil {
			return err
		}
	}

	// 更新角色菜单关联
	if req.MenuIds != nil {
		// 删除旧关联
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`DELETE FROM admin_role_menu WHERE role_id = $1 AND tenant_id = $2`,
			roleId, tenantId,
		)
		if err != nil {
			return err
		}

		// 插入新关联
		for _, menuId := range req.MenuIds {
			_, err := g.DB().Ctx(ctx).Exec(ctx,
				`INSERT INTO admin_role_menu (id, tenant_id, role_id, menu_id, created_at) VALUES ($1, $2, $3, $4, $5)`,
				utility.GenID(), tenantId, roleId, menuId, now,
			)
			if err != nil {
				return err
			}
		}
	}
	if req.DeptIds != nil {
		if err := replaceRoleDeptIds(ctx, tenantId, roleId, req.DeptIds, userId, now); err != nil {
			return err
		}
	}

	return nil
}

// Delete 删除角色
func (s *sRole) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE admin_role SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		)
		if err != nil {
			return err
		}
		// 删除角色菜单关联
		_, _ = g.DB().Ctx(ctx).Exec(ctx,
			`DELETE FROM admin_role_menu WHERE role_id = $1 AND tenant_id = $2`,
			id, tenantId,
		)
		_, _ = g.DB().Ctx(ctx).Exec(ctx,
			`DELETE FROM admin_role_dept WHERE role_id = $1 AND tenant_id = $2`,
			id, tenantId,
		)
		// 删除用户角色关联
		_, _ = g.DB().Ctx(ctx).Exec(ctx,
			`DELETE FROM admin_user_role WHERE role_id = $1 AND tenant_id = $2`,
			id, tenantId,
		)
	}
	return nil
}

// SetStatus 修改角色状态
func (s *sRole) SetStatus(ctx context.Context, id int64, status int) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE admin_role SET status=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
		status, userId, now, id, tenantId,
	)
	return err
}

// GetMenuIds 获取角色关联的菜单ID列表
func (s *sRole) GetMenuIds(ctx context.Context, roleId int64) ([]int64, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	menuVals, err := g.DB().Ctx(ctx).Raw(
		"SELECT menu_id FROM admin_role_menu WHERE role_id = $1 AND tenant_id = $2",
		roleId, tenantId,
	).Array()
	if err != nil {
		return nil, err
	}
	menuIds := make([]int64, 0, len(menuVals))
	for _, v := range menuVals {
		menuIds = append(menuIds, v.Int64())
	}
	return menuIds, nil
}
