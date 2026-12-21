package role

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/role/v1"
	"vogo/internal/model"
)

// Departments 角色授权按上级分批查询可授权的部门
func (c *ControllerV1) Departments(ctx context.Context, req *v1.DepartmentsReq) (res *v1.DepartmentsRes, err error) {
	output, err := c.roleSvc.PermissionDepartments(ctx, model.DeptListInput{Pid: req.Pid, Ids: req.Ids, Keyword: req.Keyword, Page: req.Page, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	res = &v1.DepartmentsRes{Items: []v1.PermissionDept{}, Total: output.Total}
	if err := gconv.Scan(output.Items, &res.Items); err != nil {
		return nil, err
	}
	return res, nil
}
