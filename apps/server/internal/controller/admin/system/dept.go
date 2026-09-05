package system

import (
	"context"

	v1 "vogo/api/admin/system"
	"vogo/internal/service"
)

var Dept = cDept{}

type cDept struct{}

// List 获取部门树
func (c *cDept) List(ctx context.Context, req *v1.DeptListReq) (res v1.DeptListRes, err error) {
	items, err := service.Dept().List(ctx)
	if err != nil {
		return nil, err
	}
	return mapDeptItems(items), nil
}

// Edit 创建或更新部门
func (c *cDept) Edit(ctx context.Context, req *v1.DeptEditReq) (res *v1.DeptEditRes, err error) {
	err = service.Dept().Edit(ctx, mapDeptEditInput(req))
	return &v1.DeptEditRes{}, err
}

// Delete 删除部门
func (c *cDept) Delete(ctx context.Context, req *v1.DeptDeleteReq) (res *v1.DeptDeleteRes, err error) {
	err = service.Dept().Delete(ctx, req.Ids)
	return &v1.DeptDeleteRes{}, err
}

// SetStatus 修改部门状态
func (c *cDept) SetStatus(ctx context.Context, req *v1.DeptStatusReq) (res *v1.DeptStatusRes, err error) {
	err = service.Dept().SetStatus(ctx, req.Ids, req.Status)
	return &v1.DeptStatusRes{}, err
}
