package publicnamespace

import (
	"context"

	"vogo/api/admin/configcenter/publicnamespace/v1"
	adminconfigcenterctrl "vogo/internal/controller/admin/configcenter"
)

func (c *ControllerV1) GetList(ctx context.Context, req *v1.GetListReq) (*v1.GetListRes, error) {
	data, err := c.configCenterSvc.PublicNamespaceList(ctx, req.TargetClusterId)
	if err != nil {
		return nil, err
	}
	return &v1.GetListRes{Items: adminconfigcenterctrl.ToNamespaceLinkItems(data)}, nil
}
