package category

import (
	"context"

	"vogo/api/admin/content/category/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (*v1.CreateRes, error) {
	err := c.cmsSvc.DocumentCategoryCreate(ctx, &model.CmsCategoryCreateInput{
		Pid: req.Pid, Name: req.Name, Slug: req.Slug, Status: req.Status, Sort: req.Sort, Remark: req.Remark,
	})
	return &v1.CreateRes{}, err
}
