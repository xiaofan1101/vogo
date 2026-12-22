package deptmember

import (
	"context"

	"vogo/api/admin/system/deptmember/v1"
	adminsystemctrl "vogo/internal/controller/admin/system"
	"vogo/internal/model"
)

func (c *ControllerV1) Members(ctx context.Context, in *v1.MembersReq) (*v1.MembersRes, error) {
	q := in.EmployeeQuery
	items, total, canManage, err := c.employeeSvc.List(ctx, model.EmployeeQuery{
		DeptId: q.DeptId, DeptOnly: q.DeptOnly, Unassigned: q.Unassigned, Pending: q.Pending,
		Page: q.Page, PageSize: q.PageSize, Keyword: q.Keyword, SourceId: q.SourceId, Status: q.Status,
	})
	if err != nil {
		return nil, err
	}
	return adminsystemctrl.IdentityDTO[v1.MembersRes](struct {
		Items     []model.EmployeeItem
		Total     int
		CanManage bool
	}{items, total, canManage})
}
