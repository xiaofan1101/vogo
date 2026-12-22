package session

import (
	"context"

	"vogo/api/admin/common/session/v1"
)

// GetAccessCodes 获取权限码
func (c *ControllerV1) GetAccessCodes(ctx context.Context, req *v1.GetAccessCodesReq) (res *v1.GetAccessCodesRes, err error) {
	codes, err := c.authSvc.GetAccessCodes(ctx)
	if err != nil {
		return nil, err
	}
	itemsOut := v1.GetAccessCodesRes(v1.GetAccessCodesRes(codes))
	return &itemsOut, nil
}
