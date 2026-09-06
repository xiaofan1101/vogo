package service

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/service/audituser"
	"vogo/internal/utility/batchids"
	"vogo/utility"
)

type sDept struct{}

var deptService = &sDept{}

func Dept() *sDept {
	return deptService
}

// List 获取部门树
func (s *sDept) List(ctx context.Context) (model.DeptListOutput, error) {
	tenantId := bizctx.TenantID(ctx)
	query := dao.AdminDept.Ctx(ctx).As("d").Where("d.tenant_id", tenantId)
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
			query = query.Where(fmt.Sprintf("d.id IN (%s)", buildQuestionPlaceholders(len(deptIds))), int64Args(deptIds)...)
		} else {
			query = query.Where("1 = 0")
		}
	}

	var items []struct {
		model.AuditInfo
		Id     int64  `json:"id"`
		Pid    int64  `json:"pid"`
		Name   string `json:"name"`
		Leader string `json:"leader"`
		Phone  string `json:"phone"`
		Email  string `json:"email"`
		Status int    `json:"status"`
		Sort   int    `json:"sort"`
		Remark string `json:"remark"`
	}

	if err := query.
		Fields("d.id, d.pid, d.name, d.leader, d.phone, d.email, d.status, d.sort, d.remark, d.created_by, d.updated_by, d.created_at, d.updated_at").
		Order("d.sort ASC, d.id ASC").
		Scan(&items); err != nil {
		return nil, err
	}

	// 构建扁平列表
	flat := make([]model.DeptItem, 0, len(items))
	for _, item := range items {
		flat = append(flat, model.DeptItem{
			AuditInfo: item.AuditInfo,
			Id:        item.Id,
			Pid:       item.Pid,
			Name:      item.Name,
			Leader:    item.Leader,
			Phone:     item.Phone,
			Email:     item.Email,
			Status:    item.Status,
			Sort:      item.Sort,
			Remark:    item.Remark,
		})
	}
	if err := audituser.Fill(ctx, tenantId, flat, func(item *model.DeptItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}

	return buildVisibleDeptTree(flat), nil
}

// Edit 创建或更新部门
func (s *sDept) Edit(ctx context.Context, req *model.DeptEditInput) error {
	return Tenant().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		requestContext := bizctx.Current(ctx)
		tenantId := requestContext.TenantID
		userId := requestContext.UserID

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
			if err := dao.AdminDept.Ctx(ctx).TX(tx).
				Fields("level, tree_path").LockUpdate().
				Where(do.AdminDept{Id: req.Pid, TenantId: tenantId}).
				Scan(&parent); err != nil {
				if isNoRowsError(err) {
					return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "上级部门不存在")
				}
				return err
			}
			level = parent.Level + 1
			treePath = fmt.Sprintf("%s%d/", parent.TreePath, req.Pid)
		}

		if req.Id > 0 {
			if err := checkDeptDataScopeAccess(ctx, req.Id); err != nil {
				return err
			}
			_, err := dao.AdminDept.Ctx(ctx).TX(tx).
				Where(do.AdminDept{Id: req.Id, TenantId: tenantId}).
				Data(do.AdminDept{
					Pid:       req.Pid,
					Level:     level,
					TreePath:  treePath,
					Name:      req.Name,
					Leader:    req.Leader,
					Phone:     req.Phone,
					Email:     req.Email,
					Status:    req.Status,
					Sort:      req.Sort,
					Remark:    req.Remark,
					UpdatedBy: userId,
				}).
				Update()
			return err
		}

		// 创建
		id := utility.GenID()
		_, err := dao.AdminDept.Ctx(ctx).TX(tx).Data(do.AdminDept{
			Id:        id,
			TenantId:  tenantId,
			Pid:       req.Pid,
			Level:     level,
			TreePath:  treePath,
			Name:      req.Name,
			Leader:    req.Leader,
			Phone:     req.Phone,
			Email:     req.Email,
			Status:    req.Status,
			Sort:      req.Sort,
			Remark:    req.Remark,
			CreatedBy: userId,
		}).Insert()
		return err
	})
}

// Delete 删除部门
func (s *sDept) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	requestContext := bizctx.Current(ctx)
	tenantID, actor := requestContext.TenantID, requestContext.UserID
	return Tenant().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			if err := checkDeptDataScopeAccess(ctx, id); err != nil {
				return err
			}
			row, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: id, TenantId: tenantID}).Fields("id").LockUpdate().One()
			if err != nil {
				return err
			}
			if row.IsEmpty() {
				return deletedDataInputError("部门不存在或已删除")
			}
			if err := validateDeletedDataReferences(ctx, tx, "admin_dept", id, true); err != nil {
				return err
			}
			batchID := utility.GenID()
			if err := softDeletePermissionRelationsTx(ctx, tx, tenantID, "admin_dept", id, actor, batchID); err != nil {
				return err
			}
			if _, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: id, TenantId: tenantID}).Data(do.AdminDept{DeletedBy: actor, DeleteBatchId: batchID}).Update(); err != nil {
				return err
			}
			result, err := dao.AdminDept.Ctx(ctx).TX(tx).Where(do.AdminDept{Id: id, TenantId: tenantID}).Delete()
			if err != nil {
				return err
			}
			if n, err := result.RowsAffected(); err != nil {
				return err
			} else if n != 1 {
				return deletedDataInputError("部门状态已变化")
			}
		}
		return nil
	})
}

// SetStatus 修改部门状态
func (s *sDept) SetStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "部门状态无效")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err = checkDeptDataScopeAccess(ctx, id); err != nil {
			return err
		}
	}
	requestContext := bizctx.Current(ctx)
	result, err := dao.AdminDept.Ctx(ctx).
		Where(do.AdminDept{TenantId: requestContext.TenantID}).
		WhereIn("id", ids).
		Data(do.AdminDept{Status: status, UpdatedBy: requestContext.UserID}).
		Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != int64(len(ids)) {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "部分部门不存在")
	}
	return nil
}

// buildDeptTree 构建部门树
func buildDeptTree(items []model.DeptItem, pid int64) []model.DeptItem {
	var tree []model.DeptItem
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

func buildVisibleDeptTree(items []model.DeptItem) []model.DeptItem {
	visible := make(map[int64]bool, len(items))
	for _, item := range items {
		visible[item.Id] = true
	}
	var roots []model.DeptItem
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
