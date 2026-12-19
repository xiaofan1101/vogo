package system

import (
	"context"

	v1 "vogo/api/admin/system"
	"vogo/internal/model"
	systemorg "vogo/internal/service/system/org"
)

var Dept = cDept{}

type cDept struct{}

// List 获取部门树
func (c *cDept) List(ctx context.Context, req *v1.DeptListReq) (res v1.DeptListRes, err error) {
	items, err := systemorg.Dept().List(ctx)
	if err != nil {
		return nil, err
	}
	return mapDeptItems(items), nil
}

// Edit 创建或更新部门
func (c *cDept) Edit(ctx context.Context, req *v1.DeptEditReq) (res *v1.DeptEditRes, err error) {
	err = systemorg.Dept().Edit(ctx, mapDeptEditInput(req))
	return &v1.DeptEditRes{}, err
}

// Delete 删除部门
func (c *cDept) Delete(ctx context.Context, req *v1.DeptDeleteReq) (res *v1.DeptDeleteRes, err error) {
	err = systemorg.Dept().Delete(ctx, req.Ids)
	return &v1.DeptDeleteRes{}, err
}

// SetStatus 修改部门状态
func (c *cDept) SetStatus(ctx context.Context, req *v1.DeptStatusReq) (res *v1.DeptStatusRes, err error) {
	err = systemorg.Dept().SetStatus(ctx, req.Ids, req.Status)
	return &v1.DeptStatusRes{}, err
}

func (c *cDept) Members(ctx context.Context, in *v1.DeptMembersReq) (*v1.DeptMembersRes, error) {
	q := in.EmployeeQuery
	items, total, canManage, err := systemorg.Employee().List(ctx, model.EmployeeQuery{DeptId: q.DeptId, Unassigned: q.Unassigned, Pending: q.Pending, Page: q.Page, PageSize: q.PageSize, Keyword: q.Keyword, SourceId: q.SourceId, Status: q.Status})
	if err != nil {
		return nil, err
	}
	return identityDTO[v1.DeptMembersRes](struct {
		Items     []model.EmployeeItem
		Total     int
		CanManage bool
	}{items, total, canManage})
}
func (c *cDept) MemberPrimary(ctx context.Context, in *v1.DeptMemberPrimaryReq) (*v1.DeptMemberPrimaryRes, error) {
	return &v1.DeptMemberPrimaryRes{}, systemorg.Employee().SetPrimary(ctx, in.Id, in.Version, in.DeptId)
}
func (c *cDept) MemberAssociate(ctx context.Context, in *v1.DeptMemberAssociateReq) (*v1.DeptMemberAssociateRes, error) {
	return &v1.DeptMemberAssociateRes{}, systemorg.Employee().Associate(ctx, in.FromId, in.ToId, in.FromVersion, in.ToVersion)
}

func (c *cDept) Sort(ctx context.Context, req *v1.DeptSortReq) (*v1.DeptSortRes, error) {
	err := systemorg.Dept().Sort(ctx, req.Pid, req.OriginalIds, req.Ids)
	return &v1.DeptSortRes{}, err
}
