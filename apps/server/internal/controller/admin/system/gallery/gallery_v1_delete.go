package gallery

import (
	"context"

	"vogo/api/admin/system/gallery/v1"
)

// Delete 删除图库图片
func (c *ControllerV1) Delete(ctx context.Context, req *v1.DeleteReq) (res *v1.DeleteRes, err error) {
	err = c.gallerySvc.Delete(ctx, req.Ids)
	return &v1.DeleteRes{}, err
}
