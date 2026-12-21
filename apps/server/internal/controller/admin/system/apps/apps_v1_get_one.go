package apps

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/api/admin/system/apps/v1"
)

func (c *ControllerV1) GetOne(ctx context.Context, req *v1.GetOneReq) (*v1.GetOneRes, error) {
	out, err := c.openAPIManagementSvc.AppDetail(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	res := &v1.GetOneRes{}
	if err := gconv.Scan(out.OpenAPIAppItem, &res.Item); err != nil {
		return nil, err
	}
	if out.Developer != nil {
		res.Developer = &v1.DeveloperInfo{}
		if err := gconv.Scan(out.Developer, res.Developer); err != nil {
			return nil, err
		}
	}
	return res, nil
}
