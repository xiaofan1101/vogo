package category

import (
	"context"

	"vogo/api/admin/content/category/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (*v1.UpdateRes, error) {
	err := c.cmsSvc.DocumentCategoryUpdate(ctx, &model.CmsCategoryUpdateInput{Id: req.Id, CmsCategoryCreateInput: model.CmsCategoryCreateInput{Pid: req.Pid, Name: req.Name, Slug: req.Slug, Status: req.Status, Sort: req.Sort, Remark: req.Remark}})
	return &v1.UpdateRes{}, err
}
