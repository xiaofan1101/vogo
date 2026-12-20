package gallery

import (
	"context"

	"vogo/api/admin/system/gallery/v1"
	"vogo/internal/model"
)

// Create 上传图库图片
func (c *ControllerV1) Create(ctx context.Context, req *v1.CreateReq) (res *v1.CreateRes, err error) {
	input := &model.GalleryCreateInput{Name: req.Name, Sort: req.Sort, Status: req.Status}
	if req.File != nil {
		input.File = req.File.FileHeader
	}
	id, err := c.gallerySvc.Create(ctx, input)
	if err != nil {
		return nil, err
	}
	return &v1.CreateRes{Id: id}, nil
}
