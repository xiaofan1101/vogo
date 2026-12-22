package role

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/role/v1"
	"vogo/internal/model"
)

func (c *ControllerV1) ScopePreview(ctx context.Context, req *v1.ScopePreviewReq) (*v1.ScopePreviewRes, error) {
	output, err := c.roleSvc.ScopePreview(ctx, model.RoleScopePreviewInput{UserId: req.UserId, DataScope: req.DataScope, DeptIds: req.DeptIds, IncludeOutside: req.IncludeOutside})
	if err != nil {
		return nil, err
	}
	res := &v1.ScopePreviewRes{}
	if err := gconv.Scan(output, res); err != nil {
		return nil, err
	}
	return res, nil
}
