package attachment

import (
	"context"

	"vogo/api/admin/common/attachment/v1"
)

// SignUrl 获取附件临时访问地址
func (c *ControllerV1) SignUrl(ctx context.Context, req *v1.SignUrlReq) (res *v1.SignUrlRes, err error) {
	output, err := c.attachmentSvc.SignUrl(ctx, req.Id, req.Disposition)
	if err != nil {
		return nil, err
	}
	return &v1.SignUrlRes{Url: output.URL, ExpiresAt: output.ExpiresAt}, nil
}
