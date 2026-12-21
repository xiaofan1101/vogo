package dept

import (
	"context"

	"vogo/api/admin/system/dept/v1"
	"vogo/internal/model"
)

// GetList 按上级分批查询部门
func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (res *v1.GetListRes, err error) {
	output, err := c.deptSvc.List(ctx, model.DeptListInput{Pid: req.Pid, Ids: req.Ids, Keyword: req.Keyword, Status: req.Status, Filters: req.Filters, Within: req.Within, Page: req.Page, PageSize: req.PageSize})
	if err != nil {
		return nil, err
	}
	return &v1.GetListRes{Items: mapDeptItems(output.Items), Total: output.Total}, nil
}
