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

type sDept struct{}

var deptService = &sDept{}

func Dept() *sDept {
	return deptService
}

// List 获取部门树
func (s *sDept) List(ctx context.Context) (v1.DeptListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()
	where := "d.tenant_id = $1 AND d.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	if dataScope.Scope != DataScopeAll {
		deptIds := dataScope.DeptTreeIds
		if dataScope.DeptId > 0 {
			deptIds = mergeDataScopeDeptIds([]int64{dataScope.DeptId}, deptIds)
		}
		if len(deptIds) > 0 {
			where += fmt.Sprintf(" AND d.id IN (%s)", buildCompactPlaceholders(len(deptIds), argIdx))
			args = append(args, int64Args(deptIds)...)
		} else {
			where += " AND 1 = 0"
		}
	}

	var items []struct {
		Id        int64  `json:"id"`
		Pid       int64  `json:"pid"`
		Name      string `json:"name"`
		Leader    string `json:"leader"`
		Phone     string `json:"phone"`
		Email     string `json:"email"`
		Status    int    `json:"status"`
		Sort      int    `json:"sort"`
		Remark    string `json:"remark"`
		CreatedAt string `json:"created_at"`
	}

	err = g.DB().Ctx(ctx).Raw(
		"SELECT d.id, d.pid, d.name, d.leader, d.phone, d.email, d.status, d.sort, d.remark, d.created_at FROM admin_dept d WHERE "+where+" ORDER BY d.sort ASC, d.id ASC",
		args...,
	).Scan(&items)
	if err != nil {
		return nil, err
	}

	// 构建扁平列表
	flat := make([]v1.DeptItem, 0, len(items))
	for _, item := range items {
		flat = append(flat, v1.DeptItem{
			Id:        item.Id,
			Pid:       item.Pid,
			Name:      item.Name,
			Leader:    item.Leader,
			Phone:     item.Phone,
			Email:     item.Email,
			Status:    item.Status,
			Sort:      item.Sort,
			Remark:    item.Remark,
			CreatedAt: item.CreatedAt,
		})
	}

	return buildVisibleDeptTree(flat), nil
}

// Edit 创建或更新部门
func (s *sDept) Edit(ctx context.Context, req *v1.DeptEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	// 计算 level 和 tree_path
	level := 1
	treePath := "0/"
	if req.Pid > 0 {
		if err := checkDeptDataScopeAccess(ctx, req.Pid); err != nil {
			return err
		}
		var parent struct {
			Level    int    `json:"level"`
			TreePath string `json:"tree_path"`
		}
		err := g.DB().Ctx(ctx).Raw(
			"SELECT level, tree_path FROM admin_dept WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL",
			req.Pid, tenantId,
		).Scan(&parent)
		if err != nil {
			return err
		}
		level = parent.Level + 1
		treePath = fmt.Sprintf("%s%d/", parent.TreePath, req.Pid)
	}

	if req.Id > 0 {
		if err := checkDeptDataScopeAccess(ctx, req.Id); err != nil {
			return err
		}
		// 更新
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE admin_dept SET pid=$1, level=$2, tree_path=$3, name=$4, leader=$5, phone=$6, email=$7, status=$8, sort=$9, remark=$10, updated_by=$11, updated_at=$12 WHERE id=$13 AND tenant_id=$14 AND deleted_at IS NULL`,
			req.Pid, level, treePath, req.Name, req.Leader, req.Phone, req.Email, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		return err
	}

	// 创建
	id := utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO admin_dept (id, tenant_id, pid, level, tree_path, name, leader, phone, email, status, sort, remark, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)`,
		id, tenantId, req.Pid, level, treePath, req.Name, req.Leader, req.Phone, req.Email, req.Status, req.Sort, req.Remark, userId, now,
	)
	return err
}

// Delete 删除部门
func (s *sDept) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		if err := checkDeptDataScopeAccess(ctx, id); err != nil {
			return err
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE admin_dept SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// buildDeptTree 构建部门树
func buildDeptTree(items []v1.DeptItem, pid int64) []v1.DeptItem {
	var tree []v1.DeptItem
	for _, item := range items {
		if item.Pid == pid {
			children := buildDeptTree(items, item.Id)
			if len(children) > 0 {
				item.Children = children
			}
			tree = append(tree, item)
		}
	}
	return tree
}

func buildVisibleDeptTree(items []v1.DeptItem) []v1.DeptItem {
	visible := make(map[int64]bool, len(items))
	for _, item := range items {
		visible[item.Id] = true
	}
	var roots []v1.DeptItem
	for _, item := range items {
		if item.Pid == 0 || !visible[item.Pid] {
			children := buildDeptTree(items, item.Id)
			if len(children) > 0 {
				item.Children = children
			}
			roots = append(roots, item)
		}
	}
	return roots
}
