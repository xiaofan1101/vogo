package release

import (
	"context"

	"vogo/api/admin/configcenter/release/v1"
)

func (c *ControllerV1) StopGray(ctx context.Context, req *v1.StopGrayReq) (*v1.StopGrayRes, error) {
	err := c.configCenterSvc.StopGrayRelease(ctx, req.ReleaseId)
	return &v1.StopGrayRes{}, err
}
