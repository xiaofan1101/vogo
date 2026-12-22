package gallery

import (
	"context"

	"vogo/api/admin/system/gallery/v1"
	"vogo/internal/model"
)

// Update 修改图库图片
func (c *ControllerV1) Update(ctx context.Context, req *v1.UpdateReq) (res *v1.UpdateRes, err error) {
	err = c.gallerySvc.Update(ctx, &model.GalleryUpdateInput{Id: req.Id, Name: req.Name, Sort: req.Sort, Status: req.Status})
	return &v1.UpdateRes{}, err
}
